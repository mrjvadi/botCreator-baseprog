package admin

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"
)

//go:embed static/index.html
var staticFS embed.FS

// NewMux builds the admin HTTP server's full route table. Every /api/
// route requires a server-side session (LAW-BASEPROG-ADMIN-19): the
// operator key is exchanged once at /api/login for an HttpOnly Secure
// SameSite cookie, mutations need the per-session CSRF token, and SSE
// authenticates with the same cookie — never a key in a header or URL.
func NewMux(client *Client, hub *Hub, history *History, auth *Auth) http.Handler {
	mux := http.NewServeMux()

	index, err := fs.Sub(staticFS, "static")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(index)))
	}

	mux.Handle("/api/status", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		statuses := client.Probe(4 * time.Second)
		writeJSON(w, map[string]any{
			"checked_at":         time.Now().UTC(),
			"services":           statuses,
			"all_services":       AllServices,
			"triggerable_agents": TriggerableAgents,
			"provider_agents":    ProviderAgents,
		})
	})))

	mux.Handle("/api/config", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service := r.URL.Query().Get("service")
		if service == "" {
			writeJSONError(w, http.StatusBadRequest, "?service= is required")
			return
		}
		cfg, err := client.GetConfig(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), service)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, map[string]any{"service": service, "config": cfg})
	})))

	mux.Handle("/api/status/history", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"history": history.Snapshot()})
	})))

	mux.Handle("/api/currency/symbols", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := client.ListSymbols(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()))
			if err != nil {
				writeJSONError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, map[string]any{"symbols": list})
		case http.MethodPost:
			var rec SymbolRecord
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&rec); err != nil || rec.Symbol == "" || rec.Reason == "" || !rec.Confirm {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol record: reason and confirm are required")
				return
			}
			if err := client.CreateSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), rec); err != nil {
				writeJSONError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, map[string]any{"created": true, "symbol": rec.Symbol})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "GET or POST only")
		}
	})))

	// One route for get/update/delete of a single symbol, addressed by
	// ?symbol= — same method-switch shape as /api/keys above.
	mux.Handle("/api/currency/symbol", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				writeJSONError(w, http.StatusBadRequest, "?symbol= is required")
				return
			}
			rec, err := client.GetSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), symbol)
			if err != nil {
				writeJSONError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, rec)
		case http.MethodPost, http.MethodPut:
			var rec SymbolRecord
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&rec); err != nil || rec.Symbol == "" || rec.Reason == "" || !rec.Confirm {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol record: reason and confirm are required")
				return
			}
			if err := client.UpdateSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), rec); err != nil {
				writeJSONError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, map[string]any{"updated": true, "symbol": rec.Symbol})
		case http.MethodDelete:
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				writeJSONError(w, http.StatusBadRequest, "?symbol= is required")
				return
			}
			var delBody struct {
				Reason string `json:"reason"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&delBody)
			if delBody.Reason == "" {
				writeJSONError(w, http.StatusBadRequest, "delete reason is required")
				return
			}
			if err := client.DeleteSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), symbol, delBody.Reason); err != nil {
				writeJSONError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, map[string]any{"deleted": true, "symbol": symbol})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "GET, POST, PUT, or DELETE only")
		}
	})))

	// Nil general management (round 4): the panel path to
	// svc.v1.nil.admin.<action> with signScoped project scope and
	// instance in the signed envelope. Project and instance are
	// required; an empty instance is never signed.
	mux.Handle("/api/nil/admin", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		project, instance, action := q.Get("project"), q.Get("instance"), q.Get("action")
		if project == "" || instance == "" || action == "" {
			writeJSONError(w, http.StatusBadRequest, "project, instance and action are required")
			return
		}
		// Round 5: a write action (try) is POST-only with CSRF
		// (RequireSession enforces CSRF + readonly on mutations);
		// GET try never executes, and a readonly operator is
		// refused here too, before anything is signed or sent.
		if nilAdminWriteActions[action] {
			if operatorRoleFromContext(r.Context()) != "admin" {
				writeJSONError(w, http.StatusForbidden, "readonly operator cannot perform nil admin write actions")
				return
			}
			if r.Method != http.MethodPost {
				writeJSONError(w, http.StatusMethodNotAllowed, "POST only for nil admin write actions")
				return
			}
		}
		var payload []byte
		if r.Method == http.MethodPost {
			var body json.RawMessage
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err == nil {
				payload = body
			}
		} else if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "GET or POST only")
			return
		}
		out, err := client.NilAdmin(operatorFromContext(r.Context()),
			operatorRoleFromContext(r.Context()), project, instance, action, payload)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, map[string]any{"project": project, "instance": instance,
			"action": action, "result": out})
	})))

	mux.Handle("/api/trigger", auth.RequireSession(agentControlHandler("triggered", client.Trigger)))
	mux.Handle("/api/pause", auth.RequireSession(agentControlHandler("paused", client.Pause)))
	mux.Handle("/api/resume", auth.RequireSession(agentControlHandler("resumed", client.Resume)))

	keysHandler := func(action string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			op := operatorFromContext(r.Context())
			role := operatorRoleFromContext(r.Context())
			decode := func() (KeyRequest, bool) {
				var req KeyRequest
				r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					writeJSONError(w, http.StatusBadRequest, "invalid body")
					return req, false
				}
				return req, true
			}
			switch action {
			case "list":
				if r.Method == http.MethodGet {
					recs, legacyClosed, total, err := client.ListKeys(op, role)
					if err != nil {
						writeJSONError(w, http.StatusBadGateway, err.Error())
						return
					}
					writeJSON(w, map[string]any{"keys": recs, "total": total, "legacy_closed": legacyClosed})
					return
				}
				if r.Method == http.MethodPost {
					req, ok := decode()
					if !ok {
						return
					}
					if req.Key != "" || req.NewKey != "" {
						writeJSONError(w, http.StatusBadRequest, ErrManualKeyForbidden.Error())
						return
					}
					if req.Owner == "" || req.Plan == "" || len(req.Scopes) == 0 {
						writeJSONError(w, http.StatusBadRequest, "owner, plan and scopes are required; the key is generated by the server only")
						return
					}
					rec, generated, err := client.CreateKey(op, role, req)
					if err != nil {
						writeJSONError(w, http.StatusBadGateway, err.Error())
						return
					}
					out := map[string]any{"created": true, "key": rec}
					if generated != "" {
						out["generated_key"] = generated // one-time delivery only
					}
					writeJSON(w, out)
					return
				}
				if r.Method == http.MethodDelete {
					keyID := r.URL.Query().Get("key_id")
					if keyID == "" {
						writeJSONError(w, http.StatusBadRequest, "?key_id= is required")
						return
					}
					rec, err := client.RevokeKey(op, role, keyID)
					if err != nil {
						writeJSONError(w, http.StatusBadGateway, err.Error())
						return
					}
					writeJSON(w, map[string]any{"revoked": true, "key": rec})
					return
				}
				writeJSONError(w, http.StatusMethodNotAllowed, "GET, POST, or DELETE only")
			case "rotate", "migrate":
				if r.Method != http.MethodPost {
					writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
					return
				}
				req, ok := decode()
				if !ok {
					return
				}
				if req.Key != "" || req.NewKey != "" {
					writeJSONError(w, http.StatusBadRequest, ErrManualKeyForbidden.Error())
					return
				}
				var rec KeyRecord
				var generated string
				var err error
				if action == "rotate" {
					rec, generated, err = client.RotateKey(op, role, req)
				} else {
					rec, generated, err = client.MigrateKey(op, role, req)
				}
				if err != nil {
					writeJSONError(w, http.StatusBadGateway, err.Error())
					return
				}
				out := map[string]any{action + "d": true, "key": rec}
				if generated != "" {
					out["generated_key"] = generated
				}
				writeJSON(w, out)
			case "close-legacy":
				if r.Method != http.MethodPost {
					writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
					return
				}
				closed, err := client.CloseLegacy(op, role)
				if err != nil {
					writeJSONError(w, http.StatusBadGateway, err.Error())
					return
				}
				writeJSON(w, map[string]any{"legacy_closed": true, "closed_records": closed})
			}
		}
	}
	mux.Handle("/api/keys", auth.RequireSession(keysHandler("list")))
	mux.Handle("/api/keys/rotate", auth.RequireSession(keysHandler("rotate")))
	mux.Handle("/api/keys/migrate", auth.RequireSession(keysHandler("migrate")))
	mux.Handle("/api/keys/close-legacy", auth.RequireSession(keysHandler("close-legacy")))

	mux.Handle("/api/events", auth.RequireSession(http.HandlerFunc(hub.ServeSSE)))

	mux.HandleFunc("/api/login", auth.LoginHandler)
	mux.HandleFunc("/api/session", auth.SessionHandler)
	mux.Handle("/api/logout", auth.RequireSession(http.HandlerFunc(auth.LogoutHandler)))

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	return securityHeaders(mux)
}

// securityHeaders sets CSP and friends on every panel response. The page
// is a single embedded file with inline script/style, hence unsafe-inline
// for those two; object/base/frame are locked down and all data rendered
// into the page is escaped in index.html (no inline handlers with data).
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// agentControlHandler is the shared POST {"service":..,"agent":..} ->
// fire-and-forget-publish shape behind /api/trigger, /api/pause, and
// /api/resume — they differ only in which Client method they call and
// what past-tense verb they report back.
func agentControlHandler(verb string, apply func(operator, role, service, agent string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		var body struct{ Service, Agent string }
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Service == "" || body.Agent == "" {
			writeJSONError(w, http.StatusBadRequest, "body must be {service, agent}")
			return
		}
		if err := apply(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), body.Service, body.Agent); err != nil {
			writeJSONError(w, http.StatusBadGateway, "publish failed: "+err.Error())
			return
		}
		// These subjects are fire-and-forget pub/sub (see status.go) —
		// there's no reply to wait for, and no way to know here whether
		// any process is actually listening (e.g. no ROLE=worker/all
		// process is up). The dashboard's own event feed and next status
		// poll are how an operator confirms it landed.
		writeJSON(w, map[string]any{verb: true, "service": body.Service, "agent": body.Agent})
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
