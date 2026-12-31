package main

import (
	"context"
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

	// NATS is optional in development: without it the HTTP API still works.
	// Needed in both roles: "worker" publishes agent-originated events to
	// it, "api" serves NATS requests through it.
	var nc *nats.Conn
	natsOpts := []nats.Option{nats.Name("baseprog")}
	if creds := os.Getenv("NATS_CREDS_FILE"); creds != "" {
		// LAW-NATS-01/03: authenticated identity (per-service NKey creds
		// file); the value is a path, never logged.
		natsOpts = append(natsOpts, nats.UserCredentials(creds))
	}
	// LAW-NATS-03: admin.* subjects are fail-closed. They subscribe only
	// when the operator explicitly enables them AND provides NATS
	// credentials; an unauthenticated bus can never create/revoke keys,
	// read config, or pause agents.
	adminNATS := os.Getenv("BASEPROG_ENABLE_ADMIN_NATS") == "1" && os.Getenv("NATS_CREDS_FILE") != ""
	if os.Getenv("BASEPROG_ENABLE_ADMIN_NATS") == "1" && !adminNATS {
		log.Printf("admin nats: disabled — BASEPROG_ENABLE_ADMIN_NATS=1 requires NATS_CREDS_FILE")
	}
	if conn, err := nats.Connect(cfg.Infrastructure.NATS.URL, natsOpts...); err != nil {
		log.Printf("nats: unavailable (%v) — continuing with HTTP only", err)
	} else {
		nc = conn
		defer nc.Drain()
	}

	// Unnamed function type so it's assignable to both currency.Publisher
	// and news.Publisher without a conversion — they're structurally
	// identical, just declared per-service like everything else in Config.
	var publish func(subject string, data []byte)
	if nc != nil {
		publish = func(subject string, data []byte) {
			if err := nc.Publish(subject, data); err != nil {
				log.Printf("publish %s: %v", subject, err)
			}
		}
	}

	// telegram.Subscriber's counterpart to publish above — builds a
	// subscription instead of sending one message. *nats.Conn itself
	// stays here, not passed to any service, same reasoning as publish.
	var subscribe func(subject string, handler func(data []byte)) (func(), error)
	if nc != nil {
		subscribe = func(subject string, handler func(data []byte)) (func(), error) {
			sub, err := nc.Subscribe(subject, func(m *nats.Msg) { handler(m.Data) })
			if err != nil {
				return nil, err
			}
			return func() { sub.Unsubscribe() }, nil
		}
	}

	// The third of the same family, for a service that needs to *call*
	// another one rather than listen to it: chart fetches its own prices
	// from currency (svc.v1.currency.*) instead of having them passed in.
	// Same reasoning as publish/subscribe — the connection stays here.
	var request func(ctx context.Context, subject string, data []byte) ([]byte, error)
	if nc != nil {
		request = func(ctx context.Context, subject string, data []byte) ([]byte, error) {
			m := &nats.Msg{Subject: subject, Data: data, Header: nats.Header{}}
			if tok := os.Getenv("BASEPROG_INTERNAL_TOKEN"); tok != "" {
				m.Header.Set("X-Internal-Token", tok)
			}
			msg, err := nc.RequestMsgWithContext(ctx, m)
			if err != nil {
				return nil, err
			}
			return msg.Data, nil
		}
	}

	// Traffic usage reports (LAW-BASEPROG-TRAFFIC-14): durable Redis
	// outbox, delivered to CreatorBot over traffic.v1.usage.report with a
	// unique report_id per report; retries reuse the same ID so the
	// shared-balance deduction happens exactly once. Until the CreatorBot
	// receiver exists (pending in laws/PROPAGATION.md) reports stay
	// queued and measurement is shadow-only; enforcement
	// (BASEPROG_TRAFFIC_ENFORCE=1, fail-closed reserve) must only be
	// turned on once CreatorBot implements reserve/settle.
	var trafficRec *traffic.Recorder
	if redisClient != nil {
		opts := []traffic.Option{traffic.WithEnforce(os.Getenv("BASEPROG_TRAFFIC_ENFORCE") == "1")}
		if nc != nil {
			req := func(ctx context.Context, subject string, data []byte) ([]byte, error) {
				ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				msg, err := nc.RequestWithContext(ctx, subject, data)
				if err != nil {
					return nil, err
				}
				return msg.Data, nil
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
	reg.Register(currency.New(currency.Config{CurrencyConfig: cfg.Services.Currency, Redis: redisClient, Mongo: mongoDB, Publish: publish, Subscribe: subscribe}))
	reg.Register(news.New(news.Config{NewsConfig: cfg.Services.News, Redis: redisClient, Mongo: mongoDB, Publish: publish}))
	reg.Register(movies.New(movies.Config{MoviesConfig: cfg.Services.Movies, Redis: redisClient, Mongo: mongoDB, Publish: publish}))
	reg.Register(music.New(music.Config{MusicConfig: cfg.Services.Music, Redis: redisClient, Mongo: mongoDB, Publish: publish}))
	reg.Register(jokes.New(jokes.Config{JokesConfig: cfg.Services.Jokes, Redis: redisClient, Mongo: mongoDB, Elasticsearch: esClient, Publish: publish}))
	reg.Register(fortune.New(fortune.Config{FortuneConfig: cfg.Services.Fortune, Redis: redisClient, Mongo: mongoDB, Publish: publish}))
	reg.Register(weather.New(weather.Config{WeatherConfig: cfg.Services.Weather, Redis: redisClient, Publish: publish}))
	reg.Register(dictionary.New(dictionary.Config{DictionaryConfig: cfg.Services.Dictionary, Redis: redisClient, Mongo: mongoDB, Publish: publish}))
	reg.Register(translation.New(translation.Config{TranslationConfig: cfg.Services.Translation, Redis: redisClient, Publish: publish}))
	reg.Register(telegram.New(telegram.Config{TelegramConfig: cfg.Services.Telegram, Subscribe: subscribe}))
	reg.Register(cdn.New(cdn.Config{CDNConfig: cfg.Services.CDN, Traffic: trafficRec}))
	reg.Register(chart.New(chart.Config{ChartConfig: cfg.Services.Chart, Publish: publish, Subscribe: subscribe, Request: request, SaveFile: saveFile, DeleteFile: cdnStore.Delete}))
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
	if nc != nil && runAgents && adminNATS {
		subscribeAdminControl(nc, keysStore, "admin.trigger", sched.Trigger)
		subscribeAdminControl(nc, keysStore, "admin.pause", sched.Pause)
		subscribeAdminControl(nc, keysStore, "admin.resume", sched.Resume)
	}

	// admin.keys.* let the admin panel manage the customer gateway's API
	// keys — a separate, shared apikeys.Store from httpapi's own (both
	// just read/write the same "apikeys:*" Redis keyspace, so they stay
	// consistent without sharing a Go value, same as httpapi already
	// keeping its own independent Redis client). No fallback map needed
	// here: list/create/revoke operate on Redis directly, unlike auth's
	// Lookup which needs the static API_KEYS fallback (see httpapi.New).
	// Available on any role, not just runAgents — key management isn't
	// tied to agents.
	if nc != nil && adminNATS {
		subscribeAdminKeys(nc, keysStore)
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
	}
	if nc != nil && adminNATS {
		subscribeAdminConfig(nc, keysStore, serviceConfigs)
	}

	if !runTransports {
		// worker-only: nothing to serve, nothing to shut down gracefully —
		// just run until told to stop.
		<-ctx.Done()
		log.Println("shutting down...")
		return
	}

	if nc != nil {
		if _, err := natsapi.Start(nc, reg, keysStore, trafficRec); err != nil {
			log.Fatalf("nats services: %v", err)
		}
	}

	srv := httpapi.NewWithTraffic(cfg.Server.HTTPAddr, reg, trafficRec)
	go func() {
		log.Printf("http: listening on %s", cfg.Server.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	// cdn's raw upload/serve listener — a second HTTP server, deliberately
	// separate from srv above: file bytes don't fit httpapi's JSON-body
	// transport (see internal/services/cdn/rawserver.go's own doc
	// comment). Reuses the exact same Redis-backed API-key store/fallback
	// httpapi.New builds for srv, so "create a key" works for both.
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
// short bootstrap credential (LAW-BASEPROG-AUTH-08) before any transport
// or agent starts, so a copied example env can never mint a full-scope
// legacy key or a guessable admin/internal token. API_KEYS may be empty
// (legacy path migrated/closed); the shared tokens may be unset only
// while admin NATS is disabled — enabling it makes both mandatory, so
// the panel's operations cannot be silently guaranteed to fail.
func validateBootstrapSecrets() {
	if _, err := apikeys.ParseStaticKeys(os.Getenv("API_KEYS")); err != nil {
		log.Fatalf("config: %v", err)
	}
	adminNATS := os.Getenv("BASEPROG_ENABLE_ADMIN_NATS") == "1"
	for _, name := range []string{"BASEPROG_ADMIN_TOKEN", "BASEPROG_INTERNAL_TOKEN"} {
		v := os.Getenv(name)
		if v == "" && !adminNATS {
			continue
		}
		if err := apikeys.ValidateBootstrapSecret(name, v); err != nil {
			log.Fatalf("config: %v", err)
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

// adminAuthorized checks the shared admin token header (env
// BASEPROG_ADMIN_TOKEN, same value in the panel). Unset token = reject
// all admin callers, on top of the BASEPROG_ENABLE_ADMIN_NATS+creds gate.
// Returns the operator identity the panel derived from its own credential.
func adminAuthorized(m *nats.Msg) (string, bool) {
	if m.Header == nil || !apikeys.TokenMatches(os.Getenv("BASEPROG_ADMIN_TOKEN"), m.Header.Get("X-Admin-Token")) {
		return "", false
	}
	op := strings.TrimSpace(m.Header.Get("X-Operator-Id"))
	return op, op != ""
}

// auditor is satisfied by apikeys.Store (durable Redis admin:audit).
type auditor interface {
	Audit(ctx context.Context, operator, action, target, result string) error
}

var errAuditUnavailable = errors.New("audit unavailable")

// runAudited is the one audit contract for admin writes and config
// reads (LAW-BASEPROG-ADMIN-14): durable audit before the operation
// (its failure means the operation never runs) and audit after the
// result; a failed audit-after is returned as an error, never reported
// as success. Operator identity is mandatory.
func runAudited(store auditor, operator, action, target string, op func() (any, error)) (any, error) {
	if strings.TrimSpace(operator) == "" {
		return nil, errors.New("operator identity required")
	}
	if err := store.Audit(context.Background(), operator, action, target, "requested"); err != nil {
		return nil, errAuditUnavailable
	}
	v, err := op()
	result := "applied"
	if err != nil {
		result = "error: " + err.Error()
	}
	if aerr := store.Audit(context.Background(), operator, action, target, result); aerr != nil {
		log.Printf("%s: audit-after failed for %s: %v", action, target, aerr)
		return nil, errAuditUnavailable
	}
	return v, err
}

func subscribeAdminControl(nc *nats.Conn, store *apikeys.Store, subject string, apply func(service, agent string) bool) {
	if _, err := nc.Subscribe(subject, func(m *nats.Msg) {
		op, ok := adminAuthorized(m)
		if !ok {
			log.Printf("%s: rejected unauthorized admin caller", subject)
			return
		}
		var req struct{ Service, Agent string }
		if err := json.Unmarshal(m.Data, &req); err != nil {
			log.Printf("%s: bad payload: %v", subject, err)
			return
		}
		target := req.Service + "/" + req.Agent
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

// subscribeAdminKeys wires admin.keys.* — request-reply, masked responses
// only (LAW-BASEPROG-ADMIN-09): no reply ever contains a full key value,
// including create/rotate/migrate where the operator supplied the value.
func subscribeAdminKeys(nc *nats.Conn, store *apikeys.Store) {
	respond := func(m *nats.Msg, v any) {
		data, err := json.Marshal(v)
		if err == nil {
			m.Respond(data)
		}
	}
	respondErr := func(m *nats.Msg, err error) { respond(m, map[string]string{"error": err.Error()}) }
	// audited runs one write op under the runAudited contract.
	audited := func(m *nats.Msg, action, target string, op func() (any, error)) {
		operator, ok := adminAuthorized(m)
		if !ok {
			respondErr(m, errors.New("unauthorized admin caller"))
			return
		}
		v, err := runAudited(store, operator, action, target, op)
		if err != nil {
			respondErr(m, err)
			return
		}
		respond(m, v)
	}
	sub := func(subject string, h func(*nats.Msg)) {
		if _, err := nc.Subscribe(subject, h); err != nil {
			log.Printf("%s: subscribe failed: %v", subject, err)
		}
	}

	sub("admin.keys.list", func(m *nats.Msg) {
		if _, ok := adminAuthorized(m); !ok {
			respondErr(m, errors.New("unauthorized admin caller"))
			return
		}
		recs, err := store.List(context.Background())
		if err != nil {
			respondErr(m, err)
			return
		}
		if recs == nil {
			recs = []apikeys.Record{}
		}
		respond(m, map[string]any{"keys": recs, "legacy_closed": store.LegacyClosed(context.Background())})
	})

	type keyReq struct {
		Key         string   `json:"key"`
		NewKey      string   `json:"new_key"`
		LegacyKey   string   `json:"legacy_key"`
		KeyID       string   `json:"key_id"`
		Owner       string   `json:"owner"`
		Plan        string   `json:"plan"`
		Scopes      []string `json:"scopes"`
		LegacyUntil int64    `json:"legacy_until"` // unix seconds
	}
	parse := func(m *nats.Msg) (keyReq, bool) {
		var req keyReq
		if err := json.Unmarshal(m.Data, &req); err != nil {
			respondErr(m, errors.New("invalid body"))
			return req, false
		}
		return req, true
	}

	sub("admin.keys.create", func(m *nats.Msg) {
		req, ok := parse(m)
		if !ok {
			return
		}
		audited(m, "admin.keys.create", apikeys.HashID(req.Key), func() (any, error) {
			rec, err := store.CreateV2(context.Background(), apikeys.CreateInput{
				Key: req.Key, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
			return map[string]any{"created": true, "key": rec}, err
		})
	})

	sub("admin.keys.revoke", func(m *nats.Msg) {
		req, ok := parse(m)
		if !ok {
			return
		}
		target := req.KeyID
		if target == "" && req.Key != "" {
			target = apikeys.HashID(req.Key)
		}
		audited(m, "admin.keys.revoke", target, func() (any, error) {
			if req.KeyID != "" {
				rec, err := store.RevokeByID(context.Background(), req.KeyID)
				return map[string]any{"revoked": true, "key": rec}, err
			}
			if req.Key == "" {
				return nil, errors.New(`body must be {"key_id":..}`)
			}
			if err := store.Revoke(context.Background(), req.Key); err != nil {
				return nil, err
			}
			return map[string]any{"revoked": true, "key_id": target, "masked": apikeys.Masked(target)}, nil
		})
	})

	sub("admin.keys.rotate", func(m *nats.Msg) {
		req, ok := parse(m)
		if !ok {
			return
		}
		audited(m, "admin.keys.rotate", req.KeyID, func() (any, error) {
			rec, err := store.Rotate(context.Background(), req.KeyID, apikeys.CreateInput{
				Key: req.NewKey, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes})
			return map[string]any{"rotated": true, "key": rec}, err
		})
	})

	sub("admin.keys.migrate", func(m *nats.Msg) {
		req, ok := parse(m)
		if !ok {
			return
		}
		audited(m, "admin.keys.migrate", apikeys.HashID(req.LegacyKey), func() (any, error) {
			rec, err := store.MigrateLegacy(context.Background(), req.LegacyKey,
				apikeys.CreateInput{Key: req.NewKey, Owner: req.Owner, Plan: req.Plan, Scopes: req.Scopes},
				time.Unix(req.LegacyUntil, 0).UTC())
			return map[string]any{"migrated": true, "key": rec,
				"legacy_until": time.Unix(req.LegacyUntil, 0).UTC()}, err
		})
	})

	sub("admin.keys.close-legacy", func(m *nats.Msg) {
		audited(m, "admin.keys.close-legacy", "legacy", func() (any, error) {
			closed, err := store.CloseLegacy(context.Background())
			return map[string]any{"legacy_closed": true, "closed_records": closed}, err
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

func subscribeAdminConfig(nc *nats.Conn, store *apikeys.Store, serviceConfigs map[string]any) {
	if _, err := nc.Subscribe("admin.config.get", func(m *nats.Msg) {
		op, ok := adminAuthorized(m)
		if !ok {
			m.Respond([]byte(`{"error":"unauthorized admin caller"}`))
			return
		}
		var req struct{ Service string }
		if err := json.Unmarshal(m.Data, &req); err != nil {
			m.Respond([]byte(`{"error":"body must be {\"service\":\"..\"}"}`))
			return
		}
		data, err := adminConfigGet(store, op, req.Service, serviceConfigs)
		if err != nil {
			data, _ = json.Marshal(map[string]string{"error": err.Error()})
		}
		m.Respond(data)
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
			if isSecretField(f.Name) {
				// LAW-TOKEN-01: config snapshots never carry secret
				// values (e.g. CoinMarketCapAPIKey), only *_Env names.
				if s, ok := fv.(string); ok && s != "" {
					fv = "[redacted]"
				}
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

// isSecretField reports whether a config field name holds a secret value
// (as opposed to a *_Env reference naming where the secret lives).
func isSecretField(name string) bool {
	if strings.HasSuffix(name, "Env") {
		return false
	}
	for _, marker := range []string{"APIKey", "Token", "Secret", "Password", "Seed", "PrivateKey"} {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}
