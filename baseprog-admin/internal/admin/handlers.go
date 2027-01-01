package admin

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"time"
)

//go:embed static/index.html
var staticFS embed.FS

// Uniform failure order (round 2, documented): no valid session
// is 401 before anything else; a readonly operator or a bad CSRF
// token on a mutation is 403; a wrong method for an authenticated
// admin is 405 with an Allow header. Method guards therefore run
// inside the session gate, never before it.
//
// NewMux builds the admin HTTP server's full route table. Every /api/
// route requires a server-side session (LAW-BASEPROG-ADMIN-19): the
// operator key is exchanged once at /api/login for an HttpOnly Secure
// SameSite cookie, mutations need the per-session CSRF token, and SSE
// authenticates with the same cookie — never a key in a header or URL.
func NewMux(client *Client, hub *Hub, history *History, auth *Auth) http.Handler {
	mux := http.NewServeMux()

	index, err := fs.Sub(staticFS, "static")
	if err == nil {
		files := http.FileServer(http.FS(index))
		mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !methodOnly(w, r, http.MethodGet, http.MethodHead) {
				return
			}
			if r.URL.Path != "/" && r.URL.Path != "/index.html" {
				writeJSONError(w, http.StatusNotFound, "not found")
				return
			}
			files.ServeHTTP(w, r)
		}))
	}

	mux.Handle("/api/status", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !methodOnly(w, r, http.MethodGet) {
			return
		}
		// The live registry is the only service/agent/provider
		// source (ADMIN-15 round-2 amendment): its error is
		// explicit, never a successful preset fallback.
		reg, regErr := client.Registry(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()))
		if regErr != nil {
			writeJSONError(w, http.StatusBadGateway, "live registry unavailable")
			return
		}
		statuses := client.Probe(4 * time.Second)
		writeJSON(w, map[string]any{
			"checked_at":         time.Now().UTC(),
			"services":           statuses,
			"registry":           reg,
			"registry_available": true,
		})
	})))

	mux.Handle("/api/config", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !methodOnly(w, r, http.MethodGet) {
			return
		}
		service := r.URL.Query().Get("service")
		if !client.ValidService(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), service) {
			writeJSONError(w, http.StatusBadRequest, "unknown service")
			return
		}
		cfg, err := client.GetConfig(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), service)
		if err != nil {
			writeBusError(w, err)
			return
		}
		writeJSON(w, map[string]any{"service": service, "config": cfg})
	})))

	mux.Handle("/api/status/history", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !methodOnly(w, r, http.MethodGet) {
			return
		}
		writeJSON(w, map[string]any{"history": history.Snapshot(), "in_memory": !history.Persisted(), "persisted": history.Persisted()})
	})))

	mux.Handle("/api/currency/symbols", auth.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := client.ListSymbols(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()))
			if err != nil {
				writeBusError(w, err)
				return
			}
			writeJSON(w, map[string]any{"symbols": list})
		case http.MethodPost:
			var rec SymbolRecord
			if err := decodeStrict(w, r, 1<<20, &rec); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol record")
				return
			}
			if err := validateSymbolRecord(rec); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := client.CreateSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), rec); err != nil {
				writeBusError(w, err)
				return
			}
			writeJSON(w, map[string]any{"created": true, "symbol": rec.Symbol})
		default:
			w.Header().Set("Allow", "GET, POST")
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
			if !symbolPattern.MatchString(symbol) {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol id")
				return
			}
			rec, err := client.GetSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), symbol)
			if err != nil {
				writeBusError(w, err)
				return
			}
			writeJSON(w, rec)
		case http.MethodPost, http.MethodPut:
			var rec SymbolRecord
			if err := decodeStrict(w, r, 1<<20, &rec); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol record")
				return
			}
			if err := validateSymbolRecord(rec); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := client.UpdateSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), rec); err != nil {
				writeBusError(w, err)
				return
			}
			writeJSON(w, map[string]any{"updated": true, "symbol": rec.Symbol})
		case http.MethodDelete:
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				writeJSONError(w, http.StatusBadRequest, "?symbol= is required")
				return
			}
			if !symbolPattern.MatchString(symbol) {
				writeJSONError(w, http.StatusBadRequest, "invalid symbol id")
				return
			}
			var delBody struct {
				Reason  string `json:"reason"`
				Confirm bool   `json:"confirm"`
			}
			if err := decodeStrict(w, r, 1<<16, &delBody); err != nil || !delBody.Confirm {
				writeJSONError(w, http.StatusBadRequest, "delete reason and explicit confirm are required")
				return
			}
			if !validReason(delBody.Reason) {
				writeJSONError(w, http.StatusBadRequest, "delete reason is required")
				return
			}
			if err := client.DeleteSymbol(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), symbol, delBody.Reason); err != nil {
				writeBusError(w, err)
				return
			}
			writeJSON(w, map[string]any{"deleted": true, "symbol": symbol})
		default:
			w.Header().Set("Allow", "GET, POST, PUT, DELETE")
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
				w.Header().Set("Allow", "POST")
				writeJSONError(w, http.StatusMethodNotAllowed, "POST only for nil admin write actions")
				return
			}
		}
		var payload []byte
		if r.Method == http.MethodPost {
			// Strict body (round 2): malformed JSON, a non-object
			// body, trailing data, or (for a write action) an
			// unknown field or a missing/whitespace reason or
			// missing confirm is rejected here; a broken body
			// never executes with an empty payload.
			var body map[string]json.RawMessage
			if err := decodeStrict(w, r, 1<<20, &body); err != nil || body == nil {
				writeJSONError(w, http.StatusBadRequest, "invalid nil admin body")
				return
			}
			if nilAdminWriteActions[action] {
				var reason string
				var confirm bool
				for field, raw := range body {
					switch field {
					case "reason":
						_ = json.Unmarshal(raw, &reason)
					case "confirm":
						_ = json.Unmarshal(raw, &confirm)
					case "prompt", "input", "text", "message":
					default:
						writeJSONError(w, http.StatusBadRequest, "unknown field in nil admin write body")
						return
					}
				}
				if !validReason(reason) || !confirm {
					writeJSONError(w, http.StatusBadRequest, "nil admin write reason and explicit confirm are required")
					return
				}
			}
			payload, _ = json.Marshal(body)
		} else if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET, POST")
			writeJSONError(w, http.StatusMethodNotAllowed, "GET or POST only")
			return
		}
		out, err := client.NilAdmin(operatorFromContext(r.Context()),
			operatorRoleFromContext(r.Context()), project, instance, action, payload)
		if err != nil {
			writeBusError(w, err)
			return
		}
		writeJSON(w, map[string]any{"project": project, "instance": instance,
			"action": action, "result": out})
	})))

	mux.Handle("/api/trigger", auth.RequireSession(agentControlHandler(client, "triggered",
		func(op, role, service, agent, _ string) (AgentAck, error) {
			return client.Trigger(op, role, service, agent)
		})))
	mux.Handle("/api/pause", auth.RequireSession(agentControlHandler(client, "paused", client.Pause)))
	mux.Handle("/api/resume", auth.RequireSession(agentControlHandler(client, "resumed",
		func(op, role, service, agent, _ string) (AgentAck, error) {
			return client.Resume(op, role, service, agent)
		})))

	keysHandler := func(action string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			op := operatorFromContext(r.Context())
			role := operatorRoleFromContext(r.Context())
			decode := func() (KeyRequest, bool) {
				var req KeyRequest
				if err := decodeStrict(w, r, 1<<20, &req); err != nil {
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
						writeBusError(w, err)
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
					if err := validateKeyRequest("create", req); err != nil {
						writeJSONError(w, http.StatusBadRequest, err.Error())
						return
					}
					rec, generated, err := client.CreateKey(op, role, req)
					if err != nil {
						writeBusError(w, err)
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
					if !keyIDPattern.MatchString(keyID) {
						writeJSONError(w, http.StatusBadRequest, "key_id must be the 64-hex hash id from the key list")
						return
					}
					var delBody struct {
						Reason  string `json:"reason"`
						Confirm bool   `json:"confirm"`
					}
					if err := decodeStrict(w, r, 1<<16, &delBody); err != nil || !validReason(delBody.Reason) || !delBody.Confirm {
						writeJSONError(w, http.StatusBadRequest, "revoke reason and explicit confirm are required")
						return
					}
					rec, err := client.RevokeKey(op, role, keyID, delBody.Reason)
					if err != nil {
						writeBusError(w, err)
						return
					}
					writeJSON(w, map[string]any{"revoked": true, "key": rec})
					return
				}
				w.Header().Set("Allow", "GET, POST, DELETE")
				writeJSONError(w, http.StatusMethodNotAllowed, "GET, POST, or DELETE only")
			case "rotate", "migrate":
				if r.Method != http.MethodPost {
					w.Header().Set("Allow", "POST")
					writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
					return
				}
				req, ok := decode()
				if !ok {
					return
				}
				if err := validateKeyRequest(action, req); err != nil {
					writeJSONError(w, http.StatusBadRequest, err.Error())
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
					writeBusError(w, err)
					return
				}
				out := map[string]any{action + "d": true, "key": rec}
				if generated != "" {
					out["generated_key"] = generated
				}
				writeJSON(w, out)
			case "close-legacy":
				if r.Method != http.MethodPost {
					w.Header().Set("Allow", "POST")
					writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
					return
				}
				var closeBody struct {
					Reason  string `json:"reason"`
					Confirm bool   `json:"confirm"`
				}
				if err := decodeStrict(w, r, 1<<16, &closeBody); err != nil || !validReason(closeBody.Reason) || !closeBody.Confirm {
					writeJSONError(w, http.StatusBadRequest, "close-legacy reason and explicit confirm are required")
					return
				}
				closed, err := client.CloseLegacy(op, role, closeBody.Reason)
				if err != nil {
					writeBusError(w, err)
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
		if !methodOnly(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		if client == nil || client.NC == nil || !client.NC.IsConnected() {
			writeJSONError(w, http.StatusServiceUnavailable, "bus not connected")
			return
		}
		w.Write([]byte("ok"))
	})

	return securityHeaders(mux)
}

// inlineHashes returns CSP sha256 sources for the exact inline
// <style> and <script> blocks of the embedded page, so the CSP
// needs no unsafe-inline and no external source
// (LAW-BASEPROG-ADMIN-21, F2-P1-13). Computed from the embedded
// bytes at startup, so page and policy can never drift.
func inlineHashes() (styleHash, scriptHash string) {
	raw, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		return "", ""
	}
	hash := func(tag string) string {
		re := regexp.MustCompile(`(?s)<` + tag + `>(.*?)</` + tag + `>`)
		m := re.FindSubmatch(raw)
		if m == nil {
			return ""
		}
		sum := sha256.Sum256(m[1])
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return hash("style"), hash("script")
}

// securityHeaders sets CSP and friends on every panel response.
func securityHeaders(next http.Handler) http.Handler {
	styleHash, scriptHash := inlineHashes()
	csp := "default-src 'self'; script-src 'self' " + scriptHash +
		"; style-src 'self' " + styleHash + " 'unsafe-inline'" +
		"; font-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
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
func agentControlHandler(client *Client, verb string, apply func(operator, role, service, agent, reason string) (AgentAck, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		var body struct {
			Service string `json:"service"`
			Agent   string `json:"agent"`
			Reason  string `json:"reason"`
			Confirm bool   `json:"confirm"`
		}
		// Exactly one live-registry validation per control, inside
		// publishControl (ADMIN-07 round-2 amendment).
		if err := decodeStrict(w, r, 1<<16, &body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "unknown service/agent pair")
			return
		}
		if verb == "paused" && (!validReason(body.Reason) || !body.Confirm) {
			writeJSONError(w, http.StatusBadRequest, "pause reason and explicit confirm are required")
			return
		}
		ack, err := apply(operatorFromContext(r.Context()), operatorRoleFromContext(r.Context()), body.Service, body.Agent, body.Reason)
		if errors.Is(err, ErrUnknownAgentPair) {
			writeJSONError(w, http.StatusBadRequest, "unknown service/agent pair")
			return
		}
		if err != nil {
			writeBusError(w, err)
			return
		}
		// Real ack from the server with the resulting paused state
		// (F2-P1-09), not fire-and-forget.
		writeJSON(w, map[string]any{verb: true, "service": body.Service, "agent": body.Agent, "paused": ack.Paused, "ack": ack.OK})
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
