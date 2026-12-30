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

// NewMux builds the admin HTTP server's full route table. keys may be
// empty (no ADMIN_API_KEYS configured) — every /api/ route still requires
// a valid key in that case, meaning the panel is simply unusable until
// keys are set, not silently open (same "no configured keys means no
// one is authorized yet" default as the main gateway).
func NewMux(client *Client, hub *Hub, history *History, keys KeyStore) *http.ServeMux {
	mux := http.NewServeMux()

	index, err := fs.Sub(staticFS, "static")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(index)))
	}

	mux.Handle("/api/status", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		statuses := client.Probe(4 * time.Second)
		writeJSON(w, map[string]any{
			"checked_at":         time.Now().UTC(),
			"services":           statuses,
			"all_services":       AllServices,
			"triggerable_agents": TriggerableAgents,
			"provider_agents":    ProviderAgents,
		})
	})))

	mux.Handle("/api/config", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service := r.URL.Query().Get("service")
		if service == "" {
			http.Error(w, `{"error":"?service= is required"}`, http.StatusBadRequest)
			return
		}
		cfg, err := client.GetConfig(service)
		if err != nil {
			http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"service": service, "config": cfg})
	})))

	mux.Handle("/api/status/history", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"history": history.Snapshot()})
	})))

	mux.Handle("/api/currency/symbols", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list, err := client.ListSymbols()
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"symbols": list})
		case http.MethodPost:
			var rec SymbolRecord
			if err := json.NewDecoder(r.Body).Decode(&rec); err != nil || rec.Symbol == "" {
				http.Error(w, `{"error":"invalid symbol record"}`, http.StatusBadRequest)
				return
			}
			if err := client.CreateSymbol(rec); err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"created": true, "symbol": rec.Symbol})
		default:
			http.Error(w, `{"error":"GET or POST only"}`, http.StatusMethodNotAllowed)
		}
	})))

	// One route for get/update/delete of a single symbol, addressed by
	// ?symbol= — same method-switch shape as /api/keys above.
	mux.Handle("/api/currency/symbol", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				http.Error(w, `{"error":"?symbol= is required"}`, http.StatusBadRequest)
				return
			}
			rec, err := client.GetSymbol(symbol)
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, rec)
		case http.MethodPost, http.MethodPut:
			var rec SymbolRecord
			if err := json.NewDecoder(r.Body).Decode(&rec); err != nil || rec.Symbol == "" {
				http.Error(w, `{"error":"invalid symbol record"}`, http.StatusBadRequest)
				return
			}
			if err := client.UpdateSymbol(rec); err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"updated": true, "symbol": rec.Symbol})
		case http.MethodDelete:
			symbol := r.URL.Query().Get("symbol")
			if symbol == "" {
				http.Error(w, `{"error":"?symbol= is required"}`, http.StatusBadRequest)
				return
			}
			if err := client.DeleteSymbol(symbol); err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"deleted": true, "symbol": symbol})
		default:
			http.Error(w, `{"error":"GET, POST, PUT, or DELETE only"}`, http.StatusMethodNotAllowed)
		}
	})))

	mux.Handle("/api/trigger", keys.RequireAPIKey(agentControlHandler("triggered", client.Trigger)))
	mux.Handle("/api/pause", keys.RequireAPIKey(agentControlHandler("paused", client.Pause)))
	mux.Handle("/api/resume", keys.RequireAPIKey(agentControlHandler("resumed", client.Resume)))

	mux.Handle("/api/keys", keys.RequireAPIKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			recs, err := client.ListKeys()
			if err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"keys": recs})
		case http.MethodPost:
			var body struct{ Key, Plan string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Key == "" || body.Plan == "" {
				http.Error(w, `{"error":"body must be {\"key\":..,\"plan\":..}"}`, http.StatusBadRequest)
				return
			}
			if err := client.CreateKey(body.Key, body.Plan); err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"created": true, "key": body.Key, "plan": body.Plan})
		case http.MethodDelete:
			key := r.URL.Query().Get("key")
			if key == "" {
				http.Error(w, `{"error":"?key= is required"}`, http.StatusBadRequest)
				return
			}
			if err := client.RevokeKey(key); err != nil {
				http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadGateway)
				return
			}
			writeJSON(w, map[string]any{"revoked": true, "key": key})
		default:
			http.Error(w, `{"error":"GET, POST, or DELETE only"}`, http.StatusMethodNotAllowed)
		}
	})))

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		keys.RequireAPIKey(http.HandlerFunc(hub.ServeSSE)).ServeHTTP(w, r)
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	return mux
}

// agentControlHandler is the shared POST {"service":..,"agent":..} ->
// fire-and-forget-publish shape behind /api/trigger, /api/pause, and
// /api/resume — they differ only in which Client method they call and
// what past-tense verb they report back.
func agentControlHandler(verb string, apply func(service, agent string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"POST only"}`, http.StatusMethodNotAllowed)
			return
		}
		var body struct{ Service, Agent string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Service == "" || body.Agent == "" {
			http.Error(w, `{"error":"body must be {\"service\":..,\"agent\":..}"}`, http.StatusBadRequest)
			return
		}
		if err := apply(body.Service, body.Agent); err != nil {
			http.Error(w, `{"error":"publish failed: `+err.Error()+`"}`, http.StatusBadGateway)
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
