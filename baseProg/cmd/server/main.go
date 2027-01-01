package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	"baseprog/internal/core/transport/httpapi"
	"baseprog/internal/core/transport/natsapi"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/busid"
	"baseprog/internal/platform/config"
	"baseprog/internal/platform/diskcap"
	"baseprog/internal/platform/traffic"
	"baseprog/internal/services/cdn"
	"baseprog/internal/services/currency"
	"baseprog/internal/services/currency/chart"
	"baseprog/internal/services/dictionary"
	"baseprog/internal/services/fortune"
	"baseprog/internal/services/jokes"
	"baseprog/internal/services/links"
	"baseprog/internal/services/movies"
	"baseprog/internal/services/music"
	"baseprog/internal/services/news"
	"baseprog/internal/services/stt"
	"baseprog/internal/services/telegram"
	"baseprog/internal/services/toolkit"
	"baseprog/internal/services/translation"
	"baseprog/internal/services/validation"
	"baseprog/internal/services/weather"
)

func main() {
	validateBootstrapSecrets()
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runAgents := cfg.Server.Role == config.RoleAll || cfg.Server.Role == config.RoleWorker
	runTransports := cfg.Server.Role == config.RoleAll || cfg.Server.Role == config.RoleAPI
	log.Printf("role: %s (agents=%v, transports=%v)", cfg.Server.Role, runAgents, runTransports)

	// Built once here, shared across every service that needs one — see
	// ARCHITECTURE.md for why this replaced each service's own
	// independent connect/ping/fatal-or-degrade boilerplate. Each
	// client is non-fatal at this layer (nil on failure); fatal-vs-
	// degrade stays each service's own decision (currency still refuses
	// to start without Redis, most others still degrade gracefully),
	// exactly as before this rewrite.
	redisClient := config.NewRedisClient(cfg.Infrastructure.Redis)
	mongoClient := config.NewMongoClient(ctx, cfg.Infrastructure.Mongo)
	var mongoDB *mongo.Database
	if mongoClient != nil {
		mongoDB = mongoClient.Database(config.MongoDatabaseName(cfg.Infrastructure.Mongo.URL))
	}
	esClient := config.NewElasticsearchClient(cfg.Infrastructure.Elasticsearch)

	// Bus identities (LAW-BASEPROG-INTERNAL-12): one credential and
	// connection per service plus platform/traffic. Without an
	// identity directory the bus is disabled and only HTTP serves;
	// an anonymous or shared-token bus connection is never made.
	bus := connectBus(cfg.Infrastructure.NATS.URL)
	defer bus.drain()
	publishFor := func(service string) func(subject string, data []byte) {
		return bus.publishFor(service)
	}
	subscribeFor := func(service string) func(subject string, handler func(data []byte)) (func(), error) {
		return bus.subscribeFor(service)
	}
	// Chart calls currency as the chart identity; the reply must be
	// signed by currency.
	var request func(ctx context.Context, subject string, data []byte) ([]byte, error)
	if bus != nil {
		request = func(ctx context.Context, subject string, data []byte) ([]byte, error) {
			return bus.requestAs(ctx, "chart", "currency", subject, data)
		}
	}

	// Traffic usage reports (LAW-BASEPROG-TRAFFIC-14/15): durable
	// Redis outbox; one operation_id minted before reserving is also
	// the report_id, every reserve/settle/release and the report
	// carry that binding, deduction happens only on the report
	// (deduped by report_id), settle/release only reconcile the
	// hold. Until the CreatorBot receiver exists (pending in
	// laws/PROPAGATION.md) enforcement stays off: shadow mode
	// records and queues only, sends nothing for deduction, and
	// touches no customer balance. BASEPROG_TRAFFIC_ENFORCE=1 must
	// only be turned on once CreatorBot implements reserve, report
	// dedup on report_id and traffic_ledger and it is proven.
	var trafficRec *traffic.Recorder
	if redisClient != nil {
		opts := []traffic.Option{traffic.WithEnforce(os.Getenv("BASEPROG_TRAFFIC_ENFORCE") == "1")}
		if bus != nil {
			req := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
				ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				// Signed as traffic; the ack/reserve reply must be
				// signed by creatorbot or it is forged and rejected.
				return bus.requestAs(ctx, busid.Traffic, busid.CreatorBot, subject, data)
			}
			opts = append(opts,
				traffic.WithSender(traffic.NATSSender{Request: req}),
				traffic.WithReserver(traffic.NATSReserver{Request: req}))
		}
		trafficRec = traffic.NewRecorder(traffic.NewRedisStore(redisClient), opts...)
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if n, err := trafficRec.FlushPending(ctx, 100); err == nil && n > 0 {
						log.Printf("traffic: %d queued usage reports acked", n)
					}
				}
			}
		}()
	} else {
		log.Printf("traffic: redis unavailable — usage reports have no durable outbox")
	}

	// cdn's storage, built here rather than inside cdn.New because two
	// things need it: the raw upload/download listener started further
	// down, and the chart service, which has to put every image it
	// renders somewhere permanent and delete the one it replaces. The
	// two closures below are chart's whole view of the CDN — it never
	// sees the store itself, the same way no service here sees *nats.Conn.
	// Enabled has one meaning (A2-P1-07): a disabled service is not
	// registered (no route, no subject, no agent) and its storage is
	// not built, so a worker with cdn disabled starts without it.
	cdnEnabled := cfg.Services.CDN.Enabled
	chartEnabled := cfg.Services.Chart.Enabled
	var cdnStore *cdn.Store
	if cdnEnabled || chartEnabled {
		var err error
		cdnStore, err = cdn.NewStore(cfg.Services.CDN.DataDir)
		if err != nil {
			log.Fatalf("cdn: %v", err)
		}
	}
	// LAW-BASEPROG-DISK-01 usage reporting: every service's real
	// measured disk use is logged at startup and every 5 minutes
	// from the same measurement the guard enforces; at or above
	// 80 percent of the 2 GB cap the line is a WARNING. Mongo at
	// 97 percent therefore warns in the system log, not only in a
	// human report.
	go func() {
		reportDisk := func() {
			if mongoDB != nil {
				rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				if rep, err := diskcap.MongoReport(rctx, mongoDB); err != nil {
					log.Printf("diskcap: usage service=mongo measure failed: %v", err)
				} else {
					rep.Log()
				}
				cancel()
			}
			if cfg.Services.STT.ModelPath != "" {
				if info, err := os.Stat(cfg.Services.STT.ModelPath); err == nil {
					diskcap.ReportFor("stt", info.Size()).Log()
				} else {
					log.Printf("diskcap: usage service=stt measure failed: model file not present")
				}
			}
			if cdnStore == nil {
				// cdn disabled: nothing to measure
			} else if rep, err := cdnStore.DiskUsageReport(); err != nil {
				log.Printf("diskcap: usage service=cdn measure failed: %v", err)
			} else {
				rep.Log()
			}
		}
		reportDisk()
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reportDisk()
			}
		}
	}()
	if cdnStore != nil && cfg.Services.CDN.OwnerQuotaMB > 0 {
		cdnStore.SetQuota(int64(cfg.Services.CDN.OwnerQuotaMB) << 20)
	}
	// Chart's whole view of cdn: save/delete with explicit owner;
	// delete only ever removes the same owner's file. Nil store is
	// an explicit error, never a panic (checkpoint 92 A-1).
	saveFile, deleteFile := chartFileFuncs(cdnStore, cfg.Services.CDN.PublicBaseURL)
	// A disabled chart is never constructed: no agents, no
	// subscription, no workers, no endpoint (A-1/A-2).
	var chartSvc *chart.Service
	if chartEnabled {
		chartSvc = chart.New(chart.Config{ChartConfig: cfg.Services.Chart, Publish: publishFor("chart"), Subscribe: subscribeFor("chart"), Request: request, SaveFile: saveFile, DeleteFile: deleteFile, Traffic: trafficRec})
	}

	// Every service gets registered regardless of role — Registry just
	// holds metadata (which endpoints/agents exist). What Role controls is
	// which of those get actually run below. Each service's own typed
	// config comes from cfg.Services.X (loaded centrally by
	// config.Load()); the shared Redis/Mongo/Elasticsearch clients built
	// above are injected only into the services that use them.
	reg := core.NewRegistry()
	// Constructors run only for enabled services (A-2): a disabled
	// service is never built, so it cannot fatal, seed or write.
	registerIf(reg, cfg.Services.Currency.Enabled, "currency", func() core.Service {
		return currency.New(currency.Config{CurrencyConfig: cfg.Services.Currency, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("currency"), Subscribe: subscribeFor("currency"), Chart: chartSvc})
	})
	if chartEnabled && !cfg.Services.Currency.Enabled {
		// Chart alone still serves its contract subject
		// svc.v1.currency.chart, with no currency endpoint/agent.
		reg.Register(chartOnlyService{chart: chartSvc})
	}
	registerIf(reg, cfg.Services.News.Enabled, "news", func() core.Service {
		return news.New(news.Config{NewsConfig: cfg.Services.News, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("news")})
	})
	registerIf(reg, cfg.Services.Movies.Enabled, "movies", func() core.Service {
		return movies.New(movies.Config{MoviesConfig: cfg.Services.Movies, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("movies")})
	})
	// Central stt (LAW-BASEPROG-STT-01..12): the fake simulator is
	// refused in production; without a pinned model the service is
	// registered but model_unavailable fail-closed. Music reaches it
	// only on the signed music -> stt edge with the initiating
	// instance delegation; without a bus, voice-search is explicitly
	// unavailable.
	if cfg.Services.STT.Engine == "fake" && productionEnv() {
		log.Fatalf("stt: fake simulator engine is refused in production")
	}
	var voiceClient music.VoiceTranscriber
	if bus != nil {
		voiceClient = stt.Client{Request: func(ctx context.Context, instance string, body []byte) ([]byte, error) {
			return bus.requestAsClaims(ctx, "music", "stt", stt.Subject, body,
				busid.Claims{Instance: instance, Scope: stt.Scope})
		}}
	}
	registerIf(reg, cfg.Services.Music.Enabled, "music", func() core.Service {
		return music.New(music.Config{MusicConfig: cfg.Services.Music, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("music"), Voice: voiceClient})
	})
	registerIf(reg, cfg.Services.STT.Enabled, "stt", func() core.Service {
		return stt.New(stt.Config{STTConfig: cfg.Services.STT, Redis: redisClient})
	})
	registerIf(reg, cfg.Services.Jokes.Enabled, "jokes", func() core.Service {
		return jokes.New(jokes.Config{JokesConfig: cfg.Services.Jokes, Redis: redisClient, Mongo: mongoDB, Elasticsearch: esClient, Publish: bus.publishForErr("jokes")})
	})
	registerIf(reg, cfg.Services.Fortune.Enabled, "fortune", func() core.Service {
		return fortune.New(fortune.Config{FortuneConfig: cfg.Services.Fortune, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("fortune")})
	})
	registerIf(reg, cfg.Services.Weather.Enabled, "weather", func() core.Service {
		return weather.New(weather.Config{WeatherConfig: cfg.Services.Weather, Redis: redisClient, Publish: bus.publishForErr("weather")})
	})
	registerIf(reg, cfg.Services.Dictionary.Enabled, "dictionary", func() core.Service {
		return dictionary.New(dictionary.Config{DictionaryConfig: cfg.Services.Dictionary, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("dictionary")})
	})
	registerIf(reg, cfg.Services.Translation.Enabled, "translation", func() core.Service {
		return translation.New(translation.Config{TranslationConfig: cfg.Services.Translation, Redis: redisClient, Publish: bus.publishForErr("translation")})
	})
	if cfg.Services.Telegram.SenderMode == "fake" && productionEnv() {
		log.Fatalf("telegram: fake simulator sender is refused in production")
	}
	registerIf(reg, cfg.Services.Telegram.Enabled, "telegram", func() core.Service {
		return telegram.New(telegram.Config{TelegramConfig: cfg.Services.Telegram, Subscribe: subscribeFor("telegram"), Redis: redisClient, Mongo: mongoDB})
	})
	// Wave-1 API services (LAW-BASEPROG-API-06/07/08), built
	// locally and not deployed: toolkit, validation and links
	// register only when enabled, like every other service.
	registerIf(reg, cfg.Services.Toolkit.Enabled, "toolkit", func() core.Service {
		return toolkit.New(toolkit.Config{ToolkitConfig: cfg.Services.Toolkit, Redis: redisClient})
	})
	registerIf(reg, cfg.Services.Validation.Enabled, "validation", func() core.Service {
		return validation.New(validation.Config{ValidationConfig: cfg.Services.Validation, Redis: redisClient, Mongo: mongoDB})
	})
	var linksSvc *links.Service
	if cfg.Services.Links.Enabled {
		linksSvc = links.New(links.Config{LinksConfig: cfg.Services.Links, Redis: redisClient, Mongo: mongoDB})
		reg.Register(linksSvc)
	} else {
		log.Printf("service links disabled: not constructed, no route, subject or agent")
	}
	registerIf(reg, cdnEnabled, "cdn", func() core.Service {
		return cdn.New(cdn.Config{CDNConfig: cfg.Services.CDN, Traffic: trafficRec, Store: cdnStore})
	})
	// Register the next services here — add its typed config to
	// ServicesConfig (internal/platform/config/services.go) and its
	// default values (defaults.go); nothing else in this file changes.

	// Built explicitly (rather than via reg.Run) so the *Scheduler handle
	// survives past this point — the admin.trigger subscription below
	// needs it to fulfill "run now" requests from cmd/admin.
	sched := core.NewScheduler(reg)
	if runAgents {
		sched.Start(ctx)
	}

	// admin.trigger/admin.pause/admin.resume are cmd/admin's ONLY way to
	// reach into this process — it never imports internal/core or
	// internal/services/*, it just publishes {"service":..,"agent":..} to
	// one of these subjects (see internal/admin/status.go's Client
	// methods). Only meaningful when this process is actually running
	// agents; on an API-only or NATS-less process the subscriptions are
	// simply never registered, so calls silently go nowhere (the admin
	// panel's status/event feed still shows the resulting state either
	// way). A currency provider is "disabled" the same way any other
	// agent is paused — tgju/wallex/tabdeal each have exactly one agent
	// (tgju-fetcher/wallex-ws/tabdeal-ws), so there's no separate
	// provider-enabled concept to keep in sync with this.
	keysStore := apikeys.NewStore(redisClient, staticAPIKeys())
	if bus != nil && runAgents {
		subscribeAdminControl(bus, keysStore, sched, "admin.trigger", sched.Trigger)
		subscribeAdminControl(bus, keysStore, sched, "admin.pause", sched.Pause)
		subscribeAdminControl(bus, keysStore, sched, "admin.resume", sched.Resume)
		subscribeAdminRegistry(bus, reg, sched)
	}

	// admin.keys.* let the admin panel manage the customer gateway's API
	// keys through the ONE shared apikeys.Store and Redis client every
	// transport uses (A2-P1-03). Available on any role.
	if bus != nil {
		subscribeAdminKeys(bus, keysStore)
		subscribeNil(bus)
	}

	// admin.config.get exposes each service's already-loaded, read-only
	// settings snapshot — the same cfg.Services.X value passed into that
	// service's New() above, nothing more. Safe to expose as-is: every
	// config struct in internal/platform/config/services.go deliberately
	// stores only *_Env references for secrets (e.g. TMDBTokenEnv), never
	// the secret value itself (see that file's own comments) — so there's
	// nothing to redact. This is read-only and reflects what was loaded
	// at startup; none of these services has a way to change a setting
	// live today (see ARCHITECTURE.md's admin-panel section), so this
	// endpoint doesn't pretend otherwise.
	serviceConfigs := map[string]any{
		"currency":    cfg.Services.Currency,
		"news":        cfg.Services.News,
		"movies":      cfg.Services.Movies,
		"music":       cfg.Services.Music,
		"weather":     cfg.Services.Weather,
		"jokes":       cfg.Services.Jokes,
		"fortune":     cfg.Services.Fortune,
		"dictionary":  cfg.Services.Dictionary,
		"translation": cfg.Services.Translation,
		"telegram":    cfg.Services.Telegram,
		"cdn":         cfg.Services.CDN,
		"chart":       cfg.Services.Chart,
		"stt":         cfg.Services.STT,
		"toolkit":     cfg.Services.Toolkit,
		"validation":  cfg.Services.Validation,
		"links":       cfg.Services.Links,
	}
	if bus != nil {
		subscribeAdminConfig(bus, keysStore, serviceConfigs)
	}

	if !runTransports {
		<-ctx.Done()
		log.Println("shutting down...")
		sched.Wait()
		closeClients(redisClient, mongoClient)
		return
	}

	if bus != nil {
		if _, err := natsapi.Start(bus.conns, bus.signers, reg, keysStore, bus.verifier, trafficRec); err != nil {
			log.Fatalf("nats services: %v", err)
		}
	}

	deps := httpapi.Deps{Keys: keysStore, Redis: redisClient, Recorder: trafficRec}
	if linksSvc != nil {
		deps.Redirect = linksSvc.RedirectHandler()
	}
	srv := httpapi.New(cfg.Server.HTTPAddr, reg, deps)
	listenerErr := make(chan error, 2)
	go func() {
		log.Printf("http: listening on %s", cfg.Server.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			listenerErr <- fmt.Errorf("http: %w", err)
		}
	}()

	// cdn's raw upload/serve listener — a second HTTP server, deliberately
	// separate from srv above: file bytes don't fit httpapi's JSON-body
	// transport. It shares the same Redis client and key fallback.
	var cdnRaw *cdn.RawServer
	if cdnEnabled {
		cdnRaw = cdn.NewRawServerWithOptions(cfg.Services.CDN.RawAddr, cdnStore, int64(cfg.Services.CDN.MaxUploadMB)<<20, redisClient, staticAPIKeys(), trafficRec, cdn.WithPublicBaseURL(cfg.Services.CDN.PublicBaseURL))
		go func() {
			log.Printf("cdn: raw listener on %s", cfg.Services.CDN.RawAddr)
			if err := cdnRaw.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				listenerErr <- fmt.Errorf("cdn: %w", err)
			}
		}()
	}

	select {
	case <-ctx.Done():
	case err := <-listenerErr:
		log.Printf("listener failed, shutting down: %v", err)
		stop()
	}
	log.Println("shutting down...")
	// Each server gets its own deadline; errors are reported, agents
	// are waited for, and clients are closed (A2-P2-16).
	shutdownOne := func(name string, s interface{ Shutdown(context.Context) error }) {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := s.Shutdown(shutCtx); err != nil {
			log.Printf("shutdown %s: %v", name, err)
		}
		cancel()
	}
	shutdownOne("http", srv)
	if cdnRaw != nil {
		shutdownOne("cdn", cdnRaw)
	}
	sched.Wait()
	closeClients(redisClient, mongoClient)
}

// registerIf builds and registers a service only when enabled
// (checkpoint 92 A-2): the constructor of a disabled service never
// runs, so it cannot fatal on a nil client, read a catalog, seed,
// backfill or write anything.
func registerIf(reg *core.Registry, enabled bool, name string, build func() core.Service) {
	if !enabled {
		log.Printf("service %s disabled: not constructed, no route, subject or agent", name)
		return
	}
	reg.Register(build())
}

// chartOnlyService serves chart alone (currency disabled, chart
// enabled) under currency's name so the contract subject stays
// svc.v1.currency.chart; it exposes only chart endpoints/agents.
type chartOnlyService struct{ chart *chart.Service }

func (s chartOnlyService) Name() string               { return "currency" }
func (s chartOnlyService) Version() string            { return "v1" }
func (s chartOnlyService) Endpoints() []core.Endpoint { return s.chart.Endpoints() }
func (s chartOnlyService) Agents() []core.Agent       { return s.chart.Agents() }

// chartFileFuncs is chart's whole view of cdn storage. A nil store
// (cdn and chart storage not built) is an explicit error on save
// and delete, never a nil dereference panic (A-1).
func chartFileFuncs(store *cdn.Store, publicBaseURL string) (chart.FileSaver, chart.FileDeleter) {
	save := func(data []byte, filename, contentType, owner string) (string, string, error) {
		if store == nil {
			return "", "", errors.New("chart: file storage unavailable (cdn store not built)")
		}
		meta, err := store.SaveWithOwner(data, filename, contentType, "", owner)
		if err != nil {
			return "", "", err
		}
		return meta.ID, fmt.Sprintf("%s/f/%s/%s", publicBaseURL, meta.ID, meta.Filename), nil
	}
	del := func(id, owner string) error {
		if store == nil {
			return errors.New("chart: file storage unavailable (cdn store not built)")
		}
		_, err := store.DeleteForOwner(id, owner)
		return err
	}
	return save, del
}

// closeClients closes the shared Redis/Mongo clients on shutdown;
// Elasticsearch's client has no Close in this version.
func closeClients(redisClient interface{ Close() error }, mongoClient *mongo.Client) {
	if redisClient != nil {
		if err := redisClient.Close(); err != nil {
			log.Printf("shutdown redis: %v", err)
		}
	}
	if mongoClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mongoClient.Disconnect(ctx); err != nil {
			log.Printf("shutdown mongo: %v", err)
		}
	}
}

// validateBootstrapSecrets aborts startup on a sample, placeholder, or
// short legacy key (LAW-BASEPROG-AUTH-08). The former shared admin and
// internal tokens are removed (LAW-BASEPROG-INTERNAL-12): if they are
// still set, startup fails so the operator removes them instead of
// believing they still protect anything.
func validateBootstrapSecrets() {
	if _, err := apikeys.ParseStaticKeys(os.Getenv("API_KEYS")); err != nil {
		log.Fatalf("config: %v", err)
	}
	for _, name := range []string{"BASEPROG_ADMIN_TOKEN", "BASEPROG_INTERNAL_TOKEN", "NATS_CREDS_FILE", "BASEPROG_ENABLE_ADMIN_NATS"} {
		if os.Getenv(name) != "" {
			log.Fatalf("config: %s is removed; bus identity is per-service credentials (BASEPROG_BUS_IDENTITY_DIR)", name)
		}
	}
}

// staticAPIKeys parses API_KEYS with the shared validator
// (apikeys.ParseStaticKeys, LAW-BASEPROG-AUTH-08). validateBootstrapSecrets
// has already aborted on any invalid entry before this is reached.
func staticAPIKeys() map[string]string {
	store, err := apikeys.ParseStaticKeys(os.Getenv("API_KEYS"))
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	return store
}

// adminAuthorized verifies the signed delegation envelope on an
// admin message (LAW-BASEPROG-INTERNAL-12): the sender must be the
// admin-panel identity, the operator and role come from the signed
// claims minted from the panel session, the delegation scope must
// equal this subject, and an identity field in the body is
// rejected. Write subjects require the admin role.
func adminAuthorized(bus *busWiring, m *nats.Msg, write bool) (string, bool) {
	claims, err := bus.verifier.Verify(m, m.Subject)
	if err != nil || claims.Identity != busid.AdminPanel || claims.Operator == "" ||
		claims.Scope != m.Subject || (claims.Role != "admin" && claims.Role != "readonly") {
		return "", false
	}
	if write && claims.Role != "admin" {
		return "", false
	}
	if err := busid.RejectBodyIdentity(m.Data); err != nil {
		return "", false
	}
	return claims.Operator, true
}

// respondSigned replies signed as the platform identity so the
// panel can reject a forged admin reply.
func respondSigned(bus *busWiring, m *nats.Msg, data []byte) {
	reply := &nats.Msg{Data: data, Header: nats.Header{}}
	if err := bus.signers[busid.Platform].Sign(reply, m.Subject, busid.Claims{}, time.Minute); err != nil {
		log.Printf("%s: sign reply: %v", m.Subject, err)
		return
	}
	m.RespondMsg(reply)
}

// auditor is satisfied by apikeys.Store (durable Redis admin:audit).
type auditor interface {
	Audit(ctx context.Context, operator, action, target, result string) error
	// HasIndexedRecord proves a 64-hex value is a real key_id with
	// a record in the index, not a raw hex key (A2-P1-13 round 3).
	HasIndexedRecord(ctx context.Context, id string) bool
}

var errAuditUnavailable = errors.New("audit unavailable")

// adminErrorCode classifies an admin error for audit and the reply;
// raw error text never reaches either (A2-P1-04).
func adminErrorCode(err error) string {
	switch {
	case errors.Is(err, apikeys.ErrKeyNotFound):
		return "key_not_found"
	case errors.Is(err, apikeys.ErrKeyExists):
		return "key_exists"
	case errors.Is(err, apikeys.ErrKeyNotActive):
		return "key_not_active"
	case errors.Is(err, apikeys.ErrLegacyClosed):
		return "legacy_closed"
	case errors.Is(err, apikeys.ErrSameKey):
		return "same_key"
	case errors.Is(err, apikeys.ErrUnknownPlan):
		return "unknown_plan"
	case errors.Is(err, apikeys.ErrInvalidScope):
		return "invalid_scope"
	case errors.Is(err, apikeys.ErrInvalidOwner):
		return "invalid_owner"
	case errors.Is(err, apikeys.ErrRedisUnavailable):
		return "redis_unavailable"
	case errors.Is(err, errAuditUnavailable):
		return "audit_unavailable"
	default:
		return "invalid_request"
	}
}

func adminSafeError(err error) error {
	// Allowlist only: stable codes, never raw error text that could
	// carry a record fragment (wave2). The manual-key refusal is an
	// explicit operator-facing message with no value in it.
	if errors.Is(err, apikeys.ErrManualKeyForbidden) {
		return apikeys.ErrManualKeyForbidden
	}
	return errors.New(adminErrorCode(err))
}

// runAudited is the one audit contract for admin writes and config
// reads (LAW-BASEPROG-ADMIN-14, A2-P1-13 round 2): durable audit
// before the operation (its failure means the operation never runs)
// and audit after the result, linked by a unique operation id. The
// audit-after write uses a fresh context with its own deadline,
// independent of the request/operation context, so a slow operation
// near its deadline cannot lose the after entry (and with it the
// trace of a generated key). If audit-after still fails, the error
// is explicit and recoverable: it carries the operation id and the
// real key_id so the operator can find and revoke the created key
// from the list; it is never reported as success and the generated
// key value is not delivered. Operator identity is mandatory, and
// the audit target is only ever a hashed key id or a safe name: a
// raw key mistakenly supplied as key_id is hashed before audit.
// adminOpTimeout bounds every admin operation and each audit write;
// adminMaxPayloadBytes caps every admin request body.
var adminOpTimeout = 5 * time.Second

const adminMaxPayloadBytes = 64 << 10

func adminContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), adminOpTimeout)
}

// auditTarget sanitizes an audit target (A2-P1-13 round 3, P2
// round 4): a key_id stays verbatim only when its record exists in
// the index — a 64-hex string alone may be a raw strong hex key
// pasted into key_id, and is hashed. Only a fixed internal name
// (apikeys.FixedAuditTarget) passes verbatim; every user-controlled
// target without an indexed record, at any length including a
// short safe-looking name, is hashed, so a raw secret can never
// land in the durable audit stream. The store re-checks every
// target again on write.
func auditTarget(ctx context.Context, store auditor, target string) string {
	t := strings.TrimSpace(target)
	if t == "" {
		return "unknown"
	}
	if len(t) == 64 {
		if _, err := hex.DecodeString(t); err == nil {
			if store != nil && store.HasIndexedRecord(ctx, t) {
				return strings.ToLower(t)
			}
			return apikeys.HashID(t)
		}
	}
	if apikeys.FixedAuditTarget(t) {
		return t
	}
	return apikeys.HashID(t)
}

// auditKeyTarget picks the audit target for revoke/rotate: the
// supplied key_id only when its record exists in the index, else
// the hash of whatever was supplied (raw hex, non-hex, or a
// nonexistent key_id are all hashed, never audited verbatim).
func auditKeyTarget(ctx context.Context, store auditor, keyID, key string) string {
	if id := strings.TrimSpace(keyID); id != "" {
		if store != nil && store.HasIndexedRecord(ctx, id) {
			return strings.ToLower(id)
		}
		return apikeys.HashID(id)
	}
	return apikeys.HashID(key)
}

type auditAfterError struct {
	opID  string
	keyID string
}

func (e *auditAfterError) Error() string {
	return "audit_unavailable"
}
func (e *auditAfterError) Is(target error) bool { return target == errAuditUnavailable }

func newOperationID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func runAudited(store auditor, operator, action, target string, op func() (any, error)) (any, error) {
	return runAuditedOp(store, operator, action, target, func() (any, string, error) {
		v, err := op()
		return v, "", err
	})
}

// reasonAuditor is the optional audit extension carrying the
// operator reason into the durable record (round 2).
type reasonAuditor interface {
	AuditWithReason(ctx context.Context, operator, action, target, result, reason string) error
}

func auditWrite(ctx context.Context, store auditor, operator, action, target, result, reason string) error {
	if ra, ok := store.(reasonAuditor); ok && strings.TrimSpace(reason) != "" {
		return ra.AuditWithReason(ctx, operator, action, target, result, reason)
	}
	return store.Audit(ctx, operator, action, target, result)
}

// runAuditedOp is runAudited for operations that learn their real
// target (the created key_id) only by running.
func runAuditedOp(store auditor, operator, action, target string, op func() (any, string, error)) (any, error) {
	return runAuditedOpReason(store, operator, action, target, "", op)
}

// runAuditedOpReason is runAuditedOp with the operator reason
// carried into both audit entries (round 2).
func runAuditedOpReason(store auditor, operator, action, target, reason string, op func() (any, string, error)) (any, error) {
	if strings.TrimSpace(operator) == "" {
		return nil, errors.New("operator identity required")
	}
	opID := newOperationID()
	ctx, cancel := adminContext()
	safeBefore := auditTarget(ctx, store, target)
	before := safeBefore + " op=" + opID
	err := auditWrite(ctx, store, operator, action, before, "requested", reason)
	cancel()
	if err != nil {
		return nil, errAuditUnavailable
	}
	v, realTarget, err := op()
	result := "applied"
	if err != nil {
		// Audit records the error class only, never raw internal
		// text that could carry a credential or URL (A2-P1-04).
		result = "error:" + adminErrorCode(err)
	}
	afterTarget := target
	if realTarget != "" {
		afterTarget = realTarget
	}
	// Fresh context, independent deadline: request/operation expiry
	// must not lose the audit-after entry. The after target is
	// re-proven against the index now that the operation ran, so a
	// created/revoked/rotated record keeps its real key_id while a
	// supplied raw or nonexistent value stays hashed.
	actx, acancel := adminContext()
	safeAfter := safeBefore
	if realTarget != "" {
		safeAfter = auditTarget(actx, store, afterTarget)
	}
	after := safeAfter + " op=" + opID
	aerr := auditWrite(actx, store, operator, action, after, result, reason)
	acancel()
	if aerr != nil {
		log.Printf("%s: audit-after failed op=%s target=%s: %v", action, opID, safeAfter, aerr)
		return nil, &auditAfterError{opID: opID, keyID: safeAfter}
	}
	return v, err
}

// subscribeAdminRegistry serves the live service/endpoint/agent
// registry with paused state to the panel (F2-P1-07): the panel list
// comes from here, not a hard-coded page list.
func subscribeAdminRegistry(bus *busWiring, reg *core.Registry, sched *core.Scheduler) {
	if _, err := bus.conns[busid.Platform].Subscribe("admin.registry", func(m *nats.Msg) {
		if _, ok := adminAuthorized(bus, m, false); !ok {
			respondSigned(bus, m, []byte(`{"error":"unauthorized admin caller"}`))
			return
		}
		type svcInfo struct {
			Name      string   `json:"name"`
			Endpoints []string `json:"endpoints"`
		}
		services := []svcInfo{}
		for _, svc := range reg.Services() {
			eps := []string{}
			for _, ep := range svc.Endpoints() {
				eps = append(eps, ep.Name)
			}
			services = append(services, svcInfo{Name: svc.Name(), Endpoints: eps})
		}
		// Providers come from the live registry too (ADMIN-15
		// round-2 amendment): a currency provider exists in the
		// panel list only while its fetcher/ws agent is actually
		// scheduled, with its real paused state.
		type providerInfo struct {
			ID     string `json:"id"`
			Agent  string `json:"agent"`
			Paused bool   `json:"paused"`
		}
		providers := []providerInfo{}
		agents := sched.Snapshot()
		for _, a := range agents {
			if a.Service != "currency" {
				continue
			}
			for _, suffix := range []string{"-fetcher", "-ws"} {
				if strings.HasSuffix(a.Agent, suffix) {
					providers = append(providers, providerInfo{
						ID: strings.TrimSuffix(a.Agent, suffix), Agent: a.Agent, Paused: a.Paused})
				}
			}
		}
		data, _ := json.Marshal(map[string]any{"services": services, "agents": agents, "providers": providers})
		respondSigned(bus, m, data)
	}); err != nil {
		log.Printf("admin.registry: subscribe failed: %v", err)
	}
}

func subscribeAdminControl(bus *busWiring, store *apikeys.Store, sched *core.Scheduler, subject string, apply func(service, agent string) bool) {
	if _, err := bus.conns[busid.Platform].Subscribe(subject, func(m *nats.Msg) {
		op, ok := adminAuthorized(bus, m, true)
		if !ok {
			log.Printf("%s: rejected unauthorized admin caller", subject)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"unauthorized"}`))
			return
		}
		if len(m.Data) > adminMaxPayloadBytes {
			log.Printf("%s: payload too large rejected", subject)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"payload too large"}`))
			return
		}
		var req struct {
			Service string `json:"service"`
			Agent   string `json:"agent"`
			Reason  string `json:"reason"`
			Confirm bool   `json:"confirm"`
		}
		if err := json.Unmarshal(m.Data, &req); err != nil {
			log.Printf("%s: bad payload: %v", subject, err)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"bad payload"}`))
			return
		}
		target := req.Service + "/" + req.Agent
		// Live registry only (ADMIN-15 round-2 amendment): control
		// accepts only an agent actually scheduled right now; a
		// static KnownAgent list never authorizes a stale pair.
		if _, scheduled := sched.Paused(req.Service, req.Agent); !scheduled {
			log.Printf("%s: unknown agent %s rejected", subject, target)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"unknown agent"}`))
			return
		}
		if subject == "admin.pause" && (strings.TrimSpace(req.Reason) == "" || !req.Confirm) {
			log.Printf("%s: pause without reason/confirm rejected", subject)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"pause reason and confirm required"}`))
			return
		}
		_, err := runAuditedOpReason(store, op, subject, target, req.Reason, func() (any, string, error) {
			if !apply(req.Service, req.Agent) {
				log.Printf("%s: no such agent %s", subject, target)
				return nil, "", errors.New("no_such_agent")
			}
			return nil, "", nil
		})
		if err != nil {
			log.Printf("%s: not applied or audit failed: %v", subject, err)
			respondSigned(bus, m, []byte(`{"ok":false,"error":"not applied"}`))
			return
		}
		paused, _ := sched.Paused(req.Service, req.Agent)
		ack, _ := json.Marshal(map[string]any{"ok": true, "service": req.Service, "agent": req.Agent, "paused": paused})
		respondSigned(bus, m, ack)
	}); err != nil {
		log.Printf("%s: subscribe failed: %v", subject, err)
	}
}

// adminKeyReq is the unified admin.keys.* request body. Key and
// NewKey exist only so a manually supplied customer key can be
// rejected explicitly (AUTH-05): a new key is server-generated
// only, on create, rotate, and the migration destination alike.
type adminKeyReq struct {
	Key         string   `json:"key"`
	NewKey      string   `json:"new_key"`
	LegacyKey   string   `json:"legacy_key"`
	KeyID       string   `json:"key_id"`
	Owner       string   `json:"owner"`
	Plan        string   `json:"plan"`
	Scopes      []string `json:"scopes"`
	LegacyUntil int64    `json:"legacy_until"`
	Limit       int      `json:"limit"`
	Offset      int      `json:"offset"`
	// Reason/Confirm: operator consequence confirmation for
	// revoke/close-legacy, carried into audit (round 2).
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}

// manualKeyFieldInBody reports whether the top-level JSON object
// carries a non-empty manual-key field under any known name: key
// or new_key in any case/underscore variant the JSON decoder would
// accept (KEY, New_Key, newKey, ...), including a duplicate field
// that a later empty duplicate would otherwise overwrite. The
// value itself is never returned or logged.
func manualKeyFieldInBody(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return false
	}
	for dec.More() {
		ktok, err := dec.Token()
		if err != nil {
			return false
		}
		name, ok := ktok.(string)
		if !ok {
			return false
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return false
		}
		norm := strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(name))
		if norm != "key" && norm != "newkey" {
			continue
		}
		var value string
		if err := json.Unmarshal(raw, &value); err == nil {
			if value != "" {
				return true
			}
		} else if string(raw) != "null" {
			return true
		}
	}
	return false
}

// decodeAdminKeyReq parses an admin.keys.* body. For create,
// rotate, and migrate (strict) any manual key/new_key field —
// either field, on every one of the 3 operations, not only the
// operation's primary field — is rejected with
// ErrManualKeyForbidden before any record change and before
// audit, and unknown fields are rejected instead of silently
// ignored (DisallowUnknownFields). The other admin key paths
// (list, revoke by key_id or key value, close-legacy) keep the
// previous lenient decode so valid callers do not break.
func decodeAdminKeyReq(data []byte, strict bool) (adminKeyReq, error) {
	var req adminKeyReq
	if len(data) == 0 {
		return req, nil
	}
	if !strict {
		if err := json.Unmarshal(data, &req); err != nil {
			return req, errors.New("invalid body")
		}
		return req, nil
	}
	if manualKeyFieldInBody(data) {
		return req, apikeys.ErrManualKeyForbidden
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, errors.New("invalid body")
	}
	if tok, err := dec.Token(); err != io.EOF || tok != nil {
		return req, errors.New("invalid body")
	}
	if req.Key != "" || req.NewKey != "" {
		return req, apikeys.ErrManualKeyForbidden
	}
	return req, nil
}

// executeAdminKeyOp runs one authenticated admin.keys.* operation:
// strict/manual decode first (rejection happens before audit and
// before any create/rotate/migrate), then the audited operation.
// The generated value is delivered exactly once in the reply map.
func executeAdminKeyOp(store *apikeys.Store, operator, action string, data []byte) (any, error) {
	strict := action == "admin.keys.create" || action == "admin.keys.rotate" ||
		action == "admin.keys.migrate"
	req, err := decodeAdminKeyReq(data, strict)
	if err != nil {
		return nil, err
	}
	if (action == "admin.keys.revoke" || action == "admin.keys.close-legacy") &&
		req.Reason != "" && strings.TrimSpace(req.Reason) == "" {
		return nil, errors.New("reason must not be whitespace only")
	}
	// Belt and braces: whatever manual value survived decoding is
	// handed to the store, which rejects it explicitly; in
	// practice strict decode already rejected it above.
	manual := req.Key
	if manual == "" {
		manual = req.NewKey
	}
	withGenerated := func(v map[string]any, generated string) map[string]any {
		v["generated_key"] = generated
		return v
	}
	var target string
	var op func(ctx context.Context) (any, string, error)
	switch action {
	case "admin.keys.list":
		target = "keys"
		op = func(ctx context.Context) (any, string, error) {
			recs, total, err := store.ListPage(ctx, req.Offset, req.Limit)
			if err != nil {
				return nil, "", err
			}
			if recs == nil {
				recs = []apikeys.Record{}
			}
			return map[string]any{"keys": recs, "total": total, "legacy_closed": store.LegacyClosed(ctx)}, "keys", nil
		}
	case "admin.keys.create":
		target = "generated"
		op = func(ctx context.Context) (any, string, error) {
			rec, generated, err := store.CreateV2(ctx, apikeys.CreateInput{
				Key: manual, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
			if err != nil {
				return nil, "", err
			}
			return withGenerated(map[string]any{"created": true, "key": rec}, generated), rec.KeyID, nil
		}
	case "admin.keys.revoke":
		ctx, cancel := adminContext()
		target = auditKeyTarget(ctx, store, req.KeyID, req.Key)
		cancel()
		op = func(ctx context.Context) (any, string, error) {
			if req.KeyID != "" {
				rec, err := store.RevokeByID(ctx, req.KeyID)
				if err != nil {
					return nil, "", err // after target re-derived from the before target
				}
				return map[string]any{"revoked": true, "key": rec}, rec.KeyID, nil
			}
			if req.Key == "" {
				return nil, "", errors.New("key_id is required")
			}
			if err := store.Revoke(ctx, req.Key); err != nil {
				return nil, apikeys.HashID(req.Key), err
			}
			target := apikeys.HashID(req.Key)
			return map[string]any{"revoked": true, "key_id": target, "masked": apikeys.Masked(target)}, target, nil
		}
	case "admin.keys.rotate":
		ctx, cancel := adminContext()
		target = auditKeyTarget(ctx, store, req.KeyID, "")
		cancel()
		op = func(ctx context.Context) (any, string, error) {
			rec, generated, err := store.Rotate(ctx, req.KeyID, apikeys.CreateInput{
				Key: manual, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
			if err != nil {
				return nil, "", err // after target re-derived from the before target
			}
			return withGenerated(map[string]any{"rotated": true, "key": rec}, generated), rec.KeyID, nil
		}
	case "admin.keys.migrate":
		target = apikeys.HashID(req.LegacyKey)
		op = func(ctx context.Context) (any, string, error) {
			rec, generated, err := store.MigrateLegacy(ctx, req.LegacyKey,
				apikeys.CreateInput{Key: manual, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes},
				time.Unix(req.LegacyUntil, 0).UTC())
			if err != nil {
				return nil, apikeys.HashID(req.LegacyKey), err
			}
			return withGenerated(map[string]any{"migrated": true, "key": rec,
				"legacy_until": time.Unix(req.LegacyUntil, 0).UTC()}, generated), rec.KeyID, nil
		}
	case "admin.keys.close-legacy":
		target = "legacy"
		op = func(ctx context.Context) (any, string, error) {
			closed, err := store.CloseLegacy(ctx)
			if err != nil {
				return nil, "legacy", err
			}
			return map[string]any{"legacy_closed": true, "closed_records": closed}, "legacy", nil
		}
	default:
		return nil, errors.New("unknown admin keys action")
	}
	return runAuditedOpReason(store, operator, action, target, req.Reason, func() (any, string, error) {
		ctx, cancel := adminContext()
		defer cancel()
		return op(ctx)
	})
}

// subscribeAdminKeys wires admin.keys.* — request-reply, masked
// responses only (LAW-BASEPROG-ADMIN-09), except a server-generated
// key delivered exactly once. Every subject authenticates the signed
// delegation BEFORE parsing, caps the payload, runs under a deadline
// context, and audits before/after — including the sensitive list
// read (A2-P1-13). A manual key/new_key on create/rotate/migrate
// is rejected in executeAdminKeyOp before audit (AUTH-05 round 6).
func subscribeAdminKeys(bus *busWiring, store *apikeys.Store) {
	respond := func(m *nats.Msg, v any) {
		data, err := json.Marshal(v)
		if err == nil {
			respondSigned(bus, m, data)
		}
	}
	respondErr := func(m *nats.Msg, err error) {
		respond(m, map[string]string{"error": adminSafeError(err).Error()})
	}
	handle := func(subject string, write bool) func(*nats.Msg) {
		return func(m *nats.Msg) {
			operator, ok := adminAuthorized(bus, m, write)
			if !ok {
				respondErr(m, errors.New("unauthorized admin caller"))
				return
			}
			if len(m.Data) > adminMaxPayloadBytes {
				respondErr(m, errors.New("payload too large"))
				return
			}
			v, err := executeAdminKeyOp(store, operator, subject, m.Data)
			if err != nil {
				var aerr *auditAfterError
				if errors.As(err, &aerr) {
					// Recoverable: the operation may have applied; the
					// operator gets the operation id and real key_id to
					// find/revoke it. No generated key is delivered.
					respond(m, map[string]any{"error": "audit_unavailable",
						"operation_id": aerr.opID, "key_id": aerr.keyID, "recoverable": true})
					return
				}
				respondErr(m, err)
				return
			}
			respond(m, v)
		}
	}
	for _, sub := range []struct {
		subject string
		write   bool
	}{
		{"admin.keys.list", false},
		{"admin.keys.create", true},
		{"admin.keys.revoke", true},
		{"admin.keys.rotate", true},
		{"admin.keys.migrate", true},
		{"admin.keys.close-legacy", true},
	} {
		if _, err := bus.conns[busid.Platform].Subscribe(sub.subject, handle(sub.subject, sub.write)); err != nil {
			log.Printf("%s: subscribe failed: %v", sub.subject, err)
		}
	}
}

// adminConfigGet reads one service config under the runAudited
// contract (LAW-BASEPROG-ADMIN-14): operator identity plus durable
// audit before and after; without either, no config is returned.
func adminConfigGet(store auditor, operator, service string, serviceConfigs map[string]any) ([]byte, error) {
	v, err := runAudited(store, operator, "admin.config.get", service, func() (any, error) {
		cfg, ok := serviceConfigs[service]
		if !ok {
			return nil, errors.New("unknown service " + service)
		}
		cfgJSON, err := friendlyConfigJSON(cfg)
		if err != nil {
			return nil, err
		}
		svcJSON, _ := json.Marshal(service)
		return []byte(`{"service":` + string(svcJSON) + `,"config":` + string(cfgJSON) + `}`), nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]byte), nil
}

func subscribeAdminConfig(bus *busWiring, store *apikeys.Store, serviceConfigs map[string]any) {
	if _, err := bus.conns[busid.Platform].Subscribe("admin.config.get", func(m *nats.Msg) {
		op, ok := adminAuthorized(bus, m, false)
		if !ok {
			respondSigned(bus, m, []byte(`{"error":"unauthorized admin caller"}`))
			return
		}
		if len(m.Data) > adminMaxPayloadBytes {
			respondSigned(bus, m, []byte(`{"error":"payload too large"}`))
			return
		}
		var req struct{ Service string }
		if err := json.Unmarshal(m.Data, &req); err != nil {
			respondSigned(bus, m, []byte(`{"error":"body must be {\"service\":\"..\"}"}`))
			return
		}
		data, err := adminConfigGet(store, op, req.Service, serviceConfigs)
		if err != nil {
			data, _ = json.Marshal(map[string]string{"error": adminSafeError(err).Error()})
		}
		respondSigned(bus, m, data)
	}); err != nil {
		log.Printf("admin.config.get: subscribe failed: %v", err)
	}
}

// friendlyConfigJSON marshals a config struct the same way json.Marshal
// would (exported fields, Go field names as keys — these structs only
// carry yaml tags, not json ones, and adding json tags purely to satisfy
// a settings viewer isn't worth touching 10 files for), except for two
// display improvements applied via reflection rather than struct changes:
// time.Duration fields render as their human string form ("5m0s") instead
// of a raw nanosecond count, and anonymous embedded fields (ServiceConfig,
// ProviderConfig, HTTPProviderConfig — every config struct in
// internal/platform/config/services.go embeds at least one) flatten into
// their parent object instead of nesting one level for every "inline"
// composition layer.
func friendlyConfigJSON(v any) ([]byte, error) {
	return json.Marshal(friendlyValue(reflect.ValueOf(v)))
}

var durationType = reflect.TypeOf(time.Duration(0))

func friendlyValue(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		return friendlyValue(v.Elem())
	}
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			return nil
		}
		return friendlyValue(v.Elem())
	}
	if v.Type() == durationType {
		return v.Interface().(time.Duration).String()
	}
	switch v.Kind() {
	case reflect.Struct:
		out := map[string]any{}
		t := v.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" { // unexported
				continue
			}
			fv := friendlyValue(v.Field(i))
			if isSecretField(f.Name) && !isEmptyValue(fv) {
				// Config snapshots never carry secret values, only
				// *_Env names; every type redacts (A2-P2-04).
				fv = "[redacted]"
			}
			if f.Anonymous {
				if embedded, ok := fv.(map[string]any); ok {
					for k, val := range embedded {
						out[k] = val
					}
					continue
				}
			}
			out[f.Name] = fv
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		iter := v.MapRange()
		for iter.Next() {
			k := fmt.Sprint(iter.Key().Interface())
			fv := friendlyValue(iter.Value())
			if isSecretField(k) && !isEmptyValue(fv) {
				fv = "[redacted]"
			}
			out[k] = fv
		}
		return out
	case reflect.Slice, reflect.Array:
		n := v.Len()
		out := make([]any, n)
		for i := 0; i < n; i++ {
			out[i] = friendlyValue(v.Index(i))
		}
		return out
	default:
		return v.Interface()
	}
}

// isSecretField reports whether a config field name holds a secret
// value (as opposed to a *_Env reference naming where the secret
// lives). Matching is case/separator-insensitive so map keys like
// "api_key", "chat-id" and "BotToken" all redact (A2-P2-04).
func isSecretField(name string) bool {
	if strings.HasSuffix(name, "Env") || strings.HasSuffix(strings.ToLower(name), "_env") {
		return false
	}
	norm := strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(name))
	for _, marker := range []string{"apikey", "token", "secret", "password", "passwd", "seed", "privatekey", "chatid", "credential", "authorization", "accesskey"} {
		if strings.Contains(norm, marker) {
			return true
		}
	}
	return false
}

func isEmptyValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	case bool:
		return !t
	default:
		return false
	}
}
