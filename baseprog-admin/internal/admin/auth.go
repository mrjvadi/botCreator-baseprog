// Package admin is baseProg's operations panel — status monitoring, live
// event feed, and control (agent trigger/pause, provider enable/disable,
// API key management) for a fleet of services it has no other connection
// to: it talks to them ONLY over NATS (request-reply for status/data and
// control calls that need a real reply, pub/sub for the live event feed
// and fire-and-forget control calls like trigger/pause). No direct
// import of baseProg's Go code, no direct Redis/Mongo connection of its
// own — this is a genuinely separate module/repo/deployment, not merely
// structured to become one later.
package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Operator is one panel credential's identity: who it is (written to the
// downstream audit log, LAW-BASEPROG-ADMIN-14) and its role. Role is
// "admin" (full operations) or "readonly" (server rejects every
// mutation). Identity and role come only from the credential, never
// from a request body or header (LAW-BASEPROG-ADMIN-19).
type Operator struct {
	ID   string
	Role string
}

// KeyStore holds this panel's OWN operator credentials — who may open the
// dashboard — a deliberately separate concern from the customer-facing
// gateway's API keys (which this panel can create/revoke via NATS, see
// keys.go, but does not itself use to authenticate its own operators).
// Loaded from ADMIN_API_KEYS, not API_KEYS, specifically so the two
// keyspaces are never accidentally shared or confused.
type KeyStore map[string]Operator

// minOperatorKeyLength mirrors LAW-BASEPROG-AUTH-08: a sample, placeholder,
// or short operator key must never become a real credential.
const minOperatorKeyLength = 32

// retiredSampleOperatorKeyHash is the SHA-256 of the sample operator key
// that used to ship in .env.example. The value itself is not stored in
// this repository; the hash lets startup reject a copied old example.
const retiredSampleOperatorKeyHash = "057ba03d6c44104863dc7361fe4578965d1887360f90a0895882e58a6248fc86"

var placeholderMarkers = []string{
	"example", "sample", "change-me", "placeholder",
	"replace", "your-", "your_", "todo", "xxxx",
}

func validateOperatorKey(key string) error {
	sum := sha256.Sum256([]byte(key))
	if hex.EncodeToString(sum[:]) == retiredSampleOperatorKeyHash {
		return fmt.Errorf("ADMIN_API_KEYS still holds a retired sample value; generate a fresh random credential")
	}
	lower := strings.ToLower(key)
	for _, marker := range placeholderMarkers {
		if strings.Contains(lower, marker) {
			return fmt.Errorf("ADMIN_API_KEYS looks like a placeholder; generate a fresh random credential")
		}
	}
	if len(key) < minOperatorKeyLength {
		return fmt.Errorf("ADMIN_API_KEYS key is too short: operator credentials need at least %d characters", minOperatorKeyLength)
	}
	return nil
}

// LoadKeyStore parses ADMIN_API_KEYS="key1:operator1,key2:operator2:readonly".
// The operator value is the identity used for audit; the optional third
// field is the role ("admin" default, or "readonly"). Any sample, weak,
// or malformed entry is an error — startup aborts (LAW-BASEPROG-AUTH-08)
// instead of silently dropping or accepting it.
func LoadKeyStore() (KeyStore, error) {
	store := make(KeyStore)
	for pair := range strings.SplitSeq(os.Getenv("ADMIN_API_KEYS"), ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.Split(pair, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, fmt.Errorf("ADMIN_API_KEYS entry is malformed: expected key:operator[:role]")
		}
		key := strings.TrimSpace(parts[0])
		op := Operator{ID: strings.TrimSpace(parts[1]), Role: "admin"}
		if len(parts) == 3 {
			op.Role = strings.TrimSpace(parts[2])
		}
		if key == "" || op.ID == "" {
			return nil, fmt.Errorf("ADMIN_API_KEYS entry is malformed: expected key:operator[:role]")
		}
		if op.Role != "admin" && op.Role != "readonly" {
			return nil, fmt.Errorf("ADMIN_API_KEYS entry has unknown role %q", op.Role)
		}
		if err := validateOperatorKey(key); err != nil {
			return nil, err
		}
		store[key] = op
	}
	if len(store) == 0 {
		return nil, fmt.Errorf("ADMIN_API_KEYS is required: at least one operator credential must be configured")
	}
	return store, nil
}

// ValidateSharedToken checks a shared admin/internal token at panel
// startup (LAW-BASEPROG-AUTH-08): required, not a placeholder, and at
// least minOperatorKeyLength characters, so the panel cannot start in a
// state where every admin operation is guaranteed to fail closed.
func ValidateSharedToken(name, value string) error {
	v := strings.TrimSpace(value)
	if v == "" {
		return fmt.Errorf("%s is required and must not be empty", name)
	}
	lower := strings.ToLower(v)
	for _, marker := range placeholderMarkers {
		if strings.Contains(lower, marker) {
			return fmt.Errorf("%s looks like a placeholder; generate a fresh random credential", name)
		}
	}
	if len(v) < minOperatorKeyLength {
		return fmt.Errorf("%s is too short: shared tokens need at least %d characters", name, minOperatorKeyLength)
	}
	return nil
}

type ctxKeyOperator struct{}

func operatorFromContext(ctx context.Context) string {
	op, _ := ctx.Value(ctxKeyOperator{}).(Operator)
	return op.ID
}

func operatorRoleFromContext(ctx context.Context) string {
	op, _ := ctx.Value(ctxKeyOperator{}).(Operator)
	return op.Role
}

// --- server-side sessions (LAW-BASEPROG-ADMIN-19) ---

const (
	sessionCookieName = "baseprog_admin_session"
	// Absolute session lifetime and idle timeout; whichever hits first
	// ends the session server-side.
	sessionAbsoluteTTL = 8 * time.Hour
	sessionIdleTTL     = 30 * time.Minute
	// Login lockout: this many failures from one address locks further
	// attempts (even with the right key) for loginLockDuration.
	loginMaxFailures  = 5
	loginLockDuration = 15 * time.Minute
	loginFailWindow   = 15 * time.Minute
)

type session struct {
	operator  Operator
	csrfToken string
	createdAt time.Time
	lastSeen  time.Time
}

type loginAttempts struct {
	failures    int
	windowStart time.Time
	lockedUntil time.Time
}

// Auth owns operator credentials, server-side sessions, and login
// lockout state. The raw operator key is presented once to the login
// endpoint and is never stored by the page, sent on panel API calls, or
// placed in a URL query (including SSE); the browser holds only an
// opaque session id in an HttpOnly, Secure, SameSite=Strict cookie.
type Auth struct {
	keys KeyStore
	now  func() time.Time

	mu       sync.Mutex
	sessions map[string]*session // sha256(session id) -> session
	attempts map[string]*loginAttempts
}

func NewAuth(keys KeyStore) *Auth {
	return &Auth{
		keys:     keys,
		now:      time.Now,
		sessions: make(map[string]*session),
		attempts: make(map[string]*loginAttempts),
	}
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sessionIDHash(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// originAllowed rejects a cross-origin browser request: when an Origin
// (or Referer) header is present its host must equal the request Host.
// SameSite=Strict already withholds the cookie cross-site; this is the
// second, server-side layer behind the CSRF token.
func originAllowed(r *http.Request) bool {
	for _, raw := range []string{r.Header.Get("Origin"), r.Header.Get("Referer")} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host != r.Host {
			return false
		}
		return true
	}
	return true
}

func (a *Auth) lookupOperator(key string) (Operator, bool) {
	var found Operator
	ok := false
	for k, op := range a.keys {
		if subtle.ConstantTimeCompare([]byte(k), []byte(key)) == 1 && key != "" {
			found, ok = op, true
		}
	}
	return found, ok
}

// lockedFor returns the remaining lockout for an address, if any.
func (a *Auth) lockedFor(addr string, now time.Time) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if att := a.attempts[addr]; att != nil && now.Before(att.lockedUntil) {
		return time.Until(att.lockedUntil)
	}
	return 0
}

func (a *Auth) recordFailure(addr string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	att := a.attempts[addr]
	if att == nil || now.Sub(att.windowStart) > loginFailWindow {
		att = &loginAttempts{windowStart: now}
		a.attempts[addr] = att
	}
	att.failures++
	if att.failures >= loginMaxFailures {
		att.lockedUntil = now.Add(loginLockDuration)
		att.failures = 0
		att.windowStart = now
	}
}

func (a *Auth) recordSuccess(addr string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.attempts, addr)
}

// LoginHandler exchanges the operator key (JSON body, once) for a
// server-side session cookie plus the per-session CSRF token the page
// keeps in memory only. Failed attempts are locked out per address.
func (a *Auth) LoginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if !originAllowed(r) {
		writeJSONError(w, http.StatusForbidden, "cross-origin login rejected")
		return
	}
	addr := clientAddr(r)
	now := a.now()
	if wait := a.lockedFor(addr, now); wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(wait.Seconds())+1))
		writeJSONError(w, http.StatusTooManyRequests, "too many failed login attempts; try again later")
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid body")
		return
	}
	op, ok := a.lookupOperator(strings.TrimSpace(body.Key))
	if !ok {
		a.recordFailure(addr, now)
		log.Printf("admin audit: login failed from %s", addr)
		writeJSONError(w, http.StatusUnauthorized, "missing or invalid operator key")
		return
	}
	a.recordSuccess(addr)
	id, err := randomToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "session creation failed")
		return
	}
	csrf, err := randomToken()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "session creation failed")
		return
	}
	sess := &session{operator: op, csrfToken: csrf, createdAt: now, lastSeen: now}
	a.mu.Lock()
	a.sessions[sessionIDHash(id)] = sess
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    id,
		Path:     "/",
		MaxAge:   int(sessionAbsoluteTTL.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
	log.Printf("admin audit: login operator=%s role=%s from %s", op.ID, op.Role, addr)
	writeJSON(w, map[string]any{
		"operator":   op.ID,
		"role":       op.Role,
		"csrf_token": csrf,
		"expires_at": now.Add(sessionAbsoluteTTL).UTC(),
	})
}

// sessionFromRequest resolves and touches the caller's session, enforcing
// absolute and idle expiry server-side.
func (a *Auth) sessionFromRequest(r *http.Request) (*session, string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, "", false
	}
	hash := sessionIDHash(cookie.Value)
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	sess := a.sessions[hash]
	if sess == nil {
		return nil, "", false
	}
	if now.Sub(sess.createdAt) > sessionAbsoluteTTL || now.Sub(sess.lastSeen) > sessionIdleTTL {
		delete(a.sessions, hash)
		return nil, "", false
	}
	sess.lastSeen = now
	return sess, hash, true
}

// SessionHandler reports the current session (operator, role, CSRF token)
// so a page reload can restore the UI without the raw operator key.
func (a *Auth) SessionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	sess, _, ok := a.sessionFromRequest(r)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "no valid session")
		return
	}
	writeJSON(w, map[string]any{
		"operator":   sess.operator.ID,
		"role":       sess.operator.Role,
		"csrf_token": sess.csrfToken,
		"expires_at": sess.createdAt.Add(sessionAbsoluteTTL).UTC(),
	})
}

// LogoutHandler destroys the session server-side and clears the cookie.
// It is a mutation, so it goes through RequireSession's CSRF check.
func (a *Auth) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		a.mu.Lock()
		delete(a.sessions, sessionIDHash(cookie.Value))
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
	log.Printf("admin audit: logout operator=%s", operatorFromContext(r.Context()))
	writeJSON(w, map[string]any{"logged_out": true})
}

func isMutation(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// RequireSession is the panel API gate: a valid server-side session
// cookie is the only credential. The raw operator key in a header or a
// ?key= query is rejected everywhere, including SSE (EventSource sends
// the same-origin cookie). Mutations additionally need the per-session
// CSRF token header and a same-origin Origin/Referer when present, and
// a readonly operator is rejected for every mutation server-side.
func (a *Auth) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, _, ok := a.sessionFromRequest(r)
		if !ok {
			writeJSONError(w, http.StatusUnauthorized, "no valid session")
			return
		}
		if isMutation(r.Method) {
			if !originAllowed(r) {
				writeJSONError(w, http.StatusForbidden, "cross-origin request rejected")
				return
			}
			token := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(token), []byte(sess.csrfToken)) != 1 {
				writeJSONError(w, http.StatusForbidden, "missing or invalid CSRF token")
				return
			}
			if sess.operator.Role == "readonly" {
				writeJSONError(w, http.StatusForbidden, "readonly operator cannot perform mutations")
				return
			}
		}
		ctx := context.WithValue(r.Context(), ctxKeyOperator{}, sess.operator)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
