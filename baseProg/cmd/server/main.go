package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	"baseprog/internal/platform/traffic"
	"baseprog/internal/services/cdn"
	"baseprog/internal/services/chart"
	"baseprog/internal/services/currency"
	"baseprog/internal/services/dictionary"
	"baseprog/internal/services/fortune"
	"baseprog/internal/services/jokes"
	"baseprog/internal/services/movies"
	"baseprog/internal/services/music"
	"baseprog/internal/services/news"
	"baseprog/internal/services/telegram"
	"baseprog/internal/services/translation"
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
	cdnStore, err := cdn.NewStore(cfg.Services.CDN.DataDir)
	if err != nil {
		log.Fatalf("cdn: %v", err)
	}
	saveFile := func(data []byte, filename, contentType string) (string, string, error) {
		meta, err := cdnStore.Save(data, filename, contentType, "")
		if err != nil {
			return "", "", err
		}
		return meta.ID, fmt.Sprintf("%s/f/%s/%s", cfg.Services.CDN.PublicBaseURL, meta.ID, meta.Filename), nil
	}

	// Every service gets registered regardless of role — Registry just
	// holds metadata (which endpoints/agents exist). What Role controls is
	// which of those get actually run below. Each service's own typed
	// config comes from cfg.Services.X (loaded centrally by
	// config.Load()); the shared Redis/Mongo/Elasticsearch clients built
	// above are injected only into the services that use them.
	reg := core.NewRegistry()
	reg.Register(currency.New(currency.Config{CurrencyConfig: cfg.Services.Currency, Redis: redisClient, Mongo: mongoDB, Publish: bus.publishForErr("currency"), Subscribe: subscribeFor("currency")}))
	reg.Register(news.New(news.Config{NewsConfig: cfg.Services.News, Redis: redisClient, Mongo: mongoDB, Publish: publishFor("news")}))
	reg.Register(movies.New(movies.Config{MoviesConfig: cfg.Services.Movies, Redis: redisClient, Mongo: mongoDB, Publish: publishFor("movies")}))
	reg.Register(music.New(music.Config{MusicConfig: cfg.Services.Music, Redis: redisClient, Mongo: mongoDB, Publish: publishFor("music")}))
	reg.Register(jokes.New(jokes.Config{JokesConfig: cfg.Services.Jokes, Redis: redisClient, Mongo: mongoDB, Elasticsearch: esClient, Publish: publishFor("jokes")}))
	reg.Register(fortune.New(fortune.Config{FortuneConfig: cfg.Services.Fortune, Redis: redisClient, Mongo: mongoDB, Publish: publishFor("fortune")}))
	reg.Register(weather.New(weather.Config{WeatherConfig: cfg.Services.Weather, Redis: redisClient, Publish: publishFor("weather")}))
	reg.Register(dictionary.New(dictionary.Config{DictionaryConfig: cfg.Services.Dictionary, Redis: redisClient, Mongo: mongoDB, Publish: publishFor("dictionary")}))
	reg.Register(translation.New(translation.Config{TranslationConfig: cfg.Services.Translation, Redis: redisClient, Publish: publishFor("translation")}))
	reg.Register(telegram.New(telegram.Config{TelegramConfig: cfg.Services.Telegram, Subscribe: subscribeFor("telegram")}))
	reg.Register(cdn.New(cdn.Config{CDNConfig: cfg.Services.CDN, Traffic: trafficRec}))
	reg.Register(chart.New(chart.Config{ChartConfig: cfg.Services.Chart, Publish: publishFor("chart"), Subscribe: subscribeFor("chart"), Request: request, SaveFile: saveFile, DeleteFile: cdnStore.Delete}))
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
		subscribeAdminControl(bus, keysStore, "admin.trigger", sched.Trigger)
		subscribeAdminControl(bus, keysStore, "admin.pause", sched.Pause)
		subscribeAdminControl(bus, keysStore, "admin.resume", sched.Resume)
	}

	// admin.keys.* let the admin panel manage the customer gateway's API
	// keys through the ONE shared apikeys.Store and Redis client every
	// transport uses (A2-P1-03). Available on any role.
	if bus != nil {
		subscribeAdminKeys(bus, keysStore)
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
	}
	if bus != nil {
		subscribeAdminConfig(bus, keysStore, serviceConfigs)
	}

	if !runTransports {
		// worker-only: nothing to serve, nothing to shut down gracefully —
		// just run until told to stop.
		<-ctx.Done()
		log.Println("shutting down...")
		return
	}

	if bus != nil {
		if _, err := natsapi.Start(bus.conns, bus.signers, reg, keysStore, bus.verifier, trafficRec); err != nil {
			log.Fatalf("nats services: %v", err)
		}
	}

	srv := httpapi.New(cfg.Server.HTTPAddr, reg, httpapi.Deps{
		Keys: keysStore, Redis: redisClient, Recorder: trafficRec})
	go func() {
		log.Printf("http: listening on %s", cfg.Server.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	// cdn's raw upload/serve listener — a second HTTP server, deliberately
	// separate from srv above: file bytes don't fit httpapi's JSON-body
	// transport. It shares the same Redis client and key fallback.
	cdnRaw := cdn.NewRawServer(cfg.Services.CDN.RawAddr, cdnStore, int64(cfg.Services.CDN.MaxUploadMB)<<20, redisClient, staticAPIKeys(), trafficRec)
	go func() {
		log.Printf("cdn: raw listener on %s", cfg.Services.CDN.RawAddr)
		if err := cdnRaw.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("cdn: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(shutCtx)
	cdnRaw.Shutdown(shutCtx)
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
	// Validation messages from apikeys are operator-facing and carry
	// no secret value; anything else collapses to its code.
	code := adminErrorCode(err)
	if code == "invalid_request" && strings.HasPrefix(err.Error(), "apikeys:") {
		return err
	}
	return errors.New(code)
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

// auditTarget sanitizes an audit target (A2-P1-13 round 3): a
// key_id stays verbatim only when its record exists in the index —
// a 64-hex string alone may be a raw strong hex key pasted into
// key_id, and is hashed. A short safe name (keys, legacy,
// service/agent) passes; anything else is hashed, so a raw secret
// can never land in the durable audit stream. The store re-checks
// every target again on write.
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
	if len(t) < 32 && !strings.HasPrefix(t, "bp_") {
		safe := true
		for _, r := range t {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
				r == '.' || r == '_' || r == '-' || r == '/') {
				safe = false
				break
			}
		}
		if safe {
			return t
		}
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

// runAuditedOp is runAudited for operations that learn their real
// target (the created key_id) only by running.
func runAuditedOp(store auditor, operator, action, target string, op func() (any, string, error)) (any, error) {
	if strings.TrimSpace(operator) == "" {
		return nil, errors.New("operator identity required")
	}
	opID := newOperationID()
	ctx, cancel := adminContext()
	safeBefore := auditTarget(ctx, store, target)
	before := safeBefore + " op=" + opID
	err := store.Audit(ctx, operator, action, before, "requested")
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
	aerr := store.Audit(actx, operator, action, after, result)
	acancel()
	if aerr != nil {
		log.Printf("%s: audit-after failed op=%s target=%s: %v", action, opID, safeAfter, aerr)
		return nil, &auditAfterError{opID: opID, keyID: safeAfter}
	}
	return v, err
}

func subscribeAdminControl(bus *busWiring, store *apikeys.Store, subject string, apply func(service, agent string) bool) {
	if _, err := bus.conns[busid.Platform].Subscribe(subject, func(m *nats.Msg) {
		op, ok := adminAuthorized(bus, m, true)
		if !ok {
			log.Printf("%s: rejected unauthorized admin caller", subject)
			return
		}
		if len(m.Data) > adminMaxPayloadBytes {
			log.Printf("%s: payload too large rejected", subject)
			return
		}
		var req struct{ Service, Agent string }
		if err := json.Unmarshal(m.Data, &req); err != nil {
			log.Printf("%s: bad payload: %v", subject, err)
			return
		}
		target := req.Service + "/" + req.Agent
		if !busid.KnownAgent(req.Service, req.Agent) {
			log.Printf("%s: unknown agent %s rejected", subject, target)
			return
		}
		_, err := runAudited(store, op, subject, target, func() (any, error) {
			if !apply(req.Service, req.Agent) {
				log.Printf("%s: no such agent %s", subject, target)
				return nil, errors.New("no_such_agent")
			}
			return nil, nil
		})
		if err != nil {
			log.Printf("%s: not applied or audit failed: %v", subject, err)
		}
	}); err != nil {
		log.Printf("%s: subscribe failed: %v", subject, err)
	}
}

// subscribeAdminKeys wires admin.keys.* — request-reply, masked
// responses only (LAW-BASEPROG-ADMIN-09), except a server-generated
// key delivered exactly once. Every subject authenticates the signed
// delegation BEFORE parsing, caps the payload, runs under a deadline
// context, and audits before/after — including the sensitive list
// read (A2-P1-13).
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
	type keyReq struct {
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
	}
	// handle authenticates first, then caps and parses, then runs op
	// under audit with a deadline context.
	handle := func(m *nats.Msg, write bool, action string,
		target func(keyReq) string,
		op func(ctx context.Context, req keyReq) (any, string, error)) {
		operator, ok := adminAuthorized(bus, m, write)
		if !ok {
			respondErr(m, errors.New("unauthorized admin caller"))
			return
		}
		if len(m.Data) > adminMaxPayloadBytes {
			respondErr(m, errors.New("payload too large"))
			return
		}
		var req keyReq
		if len(m.Data) > 0 {
			if err := json.Unmarshal(m.Data, &req); err != nil {
				respondErr(m, errors.New("invalid body"))
				return
			}
		}
		v, err := runAuditedOp(store, operator, action, target(req), func() (any, string, error) {
			ctx, cancel := adminContext()
			defer cancel()
			return op(ctx, req)
		})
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
	sub := func(subject string, h func(*nats.Msg)) {
		if _, err := bus.conns[busid.Platform].Subscribe(subject, h); err != nil {
			log.Printf("%s: subscribe failed: %v", subject, err)
		}
	}
	// keyOrGenerated returns the supplied key, or generates one and
	// marks it for one-time delivery in the reply.
	keyOrGenerated := func(supplied string) (key, generated string, err error) {
		if supplied != "" {
			return supplied, "", nil
		}
		generated, err = apikeys.GenerateKey()
		return generated, generated, err
	}
	withGenerated := func(v map[string]any, generated string) map[string]any {
		if generated != "" {
			v["generated_key"] = generated
		}
		return v
	}

	sub("admin.keys.list", func(m *nats.Msg) {
		handle(m, false, "admin.keys.list", func(keyReq) string { return "keys" },
			func(ctx context.Context, req keyReq) (any, string, error) {
				recs, total, err := store.ListPage(ctx, req.Offset, req.Limit)
				if err != nil {
					return nil, "", err
				}
				if recs == nil {
					recs = []apikeys.Record{}
				}
				return map[string]any{"keys": recs, "total": total, "legacy_closed": store.LegacyClosed(ctx)}, "keys", nil
			})
	})
	sub("admin.keys.create", func(m *nats.Msg) {
		handle(m, true, "admin.keys.create",
			func(req keyReq) string {
				if req.Key == "" {
					return "generated"
				}
				return apikeys.HashID(req.Key)
			},
			func(ctx context.Context, req keyReq) (any, string, error) {
				key, generated, err := keyOrGenerated(req.Key)
				if err != nil {
					return nil, "", err
				}
				rec, err := store.CreateV2(ctx, apikeys.CreateInput{
					Key: key, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
				if err != nil {
					return nil, apikeys.HashID(key), err
				}
				return withGenerated(map[string]any{"created": true, "key": rec}, generated), rec.KeyID, nil
			})
	})
	sub("admin.keys.revoke", func(m *nats.Msg) {
		handle(m, true, "admin.keys.revoke",
			func(req keyReq) string {
				ctx, cancel := adminContext()
				defer cancel()
				return auditKeyTarget(ctx, store, req.KeyID, req.Key)
			},
			func(ctx context.Context, req keyReq) (any, string, error) {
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
			})
	})
	sub("admin.keys.rotate", func(m *nats.Msg) {
		handle(m, true, "admin.keys.rotate", func(req keyReq) string {
			ctx, cancel := adminContext()
			defer cancel()
			return auditKeyTarget(ctx, store, req.KeyID, "")
		},
			func(ctx context.Context, req keyReq) (any, string, error) {
				key, generated, err := keyOrGenerated(req.NewKey)
				if err != nil {
					return nil, "", err
				}
				rec, err := store.Rotate(ctx, req.KeyID, apikeys.CreateInput{
					Key: key, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
				if err != nil {
					return nil, "", err // after target re-derived from the before target
				}
				return withGenerated(map[string]any{"rotated": true, "key": rec}, generated), rec.KeyID, nil
			})
	})
	sub("admin.keys.migrate", func(m *nats.Msg) {
		handle(m, true, "admin.keys.migrate",
			func(req keyReq) string { return apikeys.HashID(req.LegacyKey) },
			func(ctx context.Context, req keyReq) (any, string, error) {
				key, generated, err := keyOrGenerated(req.NewKey)
				if err != nil {
					return nil, "", err
				}
				rec, err := store.MigrateLegacy(ctx, req.LegacyKey,
					apikeys.CreateInput{Key: key, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes},
					time.Unix(req.LegacyUntil, 0).UTC())
				if err != nil {
					return nil, apikeys.HashID(req.LegacyKey), err
				}
				return withGenerated(map[string]any{"migrated": true, "key": rec,
					"legacy_until": time.Unix(req.LegacyUntil, 0).UTC()}, generated), rec.KeyID, nil
			})
	})
	sub("admin.keys.close-legacy", func(m *nats.Msg) {
		handle(m, true, "admin.keys.close-legacy", func(keyReq) string { return "legacy" },
			func(ctx context.Context, req keyReq) (any, string, error) {
				closed, err := store.CloseLegacy(ctx)
				if err != nil {
					return nil, "legacy", err
				}
				return map[string]any{"legacy_closed": true, "closed_records": closed}, "legacy", nil
			})
	})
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
