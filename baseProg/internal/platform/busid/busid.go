// Package busid is the internal bus identity boundary
// (LAW-BASEPROG-INTERNAL-12): every service, the platform core, the
// traffic sender, the admin panel, and each named consumer project has
// its own NKey credential; there is no shared admin/internal token.
// Core NATS does not tell a subscriber who published a message, so
// every internal, admin, event, and traffic message also carries a
// signed envelope binding identity (and, for operator commands, the
// operator/role/scope delegation) to that credential. Identity never
// comes from the message body.
package busid

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// Envelope header names. The same names are the wire contract the
// admin panel (separate Go module) implements in its own copy.
const (
	HeaderIdentity  = "X-Bus-Identity"
	HeaderTimestamp = "X-Bus-Timestamp"
	HeaderExpires   = "X-Bus-Expires"
	HeaderNonce     = "X-Bus-Nonce"
	HeaderOperator  = "X-Bus-Operator"
	HeaderRole      = "X-Bus-Role"
	HeaderScope     = "X-Bus-Scope"
	HeaderInstance  = "X-Bus-Instance"
	HeaderSignature = "X-Bus-Signature"
)

// MaxEnvelopeLifetime bounds how long a signed envelope stays valid;
// operator delegations are minted for 60s, events for 120s.
const MaxEnvelopeLifetime = 300 * time.Second

// Signer is one identity's private credential. The seed never leaves
// the process and is never logged.
type Signer struct {
	Identity string
	kp       nkeys.KeyPair
}

// LoadSigner reads <dir>/<identity>.seed (mode 0600 expected; a
// group/world-readable seed is rejected) and derives the identity.
func LoadSigner(dir, identity string) (*Signer, error) {
	if !KnownIdentity(identity) {
		return nil, fmt.Errorf("busid: unknown identity %q", identity)
	}
	path := filepath.Join(dir, identity+".seed")
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("busid: identity %s credential: %w", identity, err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("busid: identity %s credential file must not be group/world accessible", identity)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("busid: identity %s credential: %w", identity, err)
	}
	return SignerFromSeed(identity, []byte(strings.TrimSpace(string(raw))))
}

// SignerFromSeed builds a signer from a raw NKey user seed.
func SignerFromSeed(identity string, seed []byte) (*Signer, error) {
	kp, err := nkeys.FromSeed(seed)
	if err != nil {
		return nil, fmt.Errorf("busid: identity %s seed invalid", identity)
	}
	pub, err := kp.PublicKey()
	if err != nil || !strings.HasPrefix(pub, "U") {
		return nil, fmt.Errorf("busid: identity %s seed is not a user seed", identity)
	}
	return &Signer{Identity: identity, kp: kp}, nil
}

// PublicKey returns the NKey public key for the registry/server ACL.
func (s *Signer) PublicKey() string {
	pub, _ := s.kp.PublicKey()
	return pub
}

// NATSOption authenticates the connection as this identity.
func (s *Signer) NATSOption() nats.Option {
	pub := s.PublicKey()
	return nats.Nkey(pub, func(nonce []byte) ([]byte, error) { return s.kp.Sign(nonce) })
}

// Claims is the signed delegation context carried in the envelope.
// Operator/Role/Scope are set only for operator commands minted by
// the admin panel from its authenticated session; a service-to-service
// call leaves them empty and is authorized by its edge alone.
// Instance is the consumer project instance the credential belongs
// to (LAW-BASEPROG-NIL-03 round 3): nil contract and nil admin calls
// must carry a non-empty registered instance inside the signed
// envelope, never in the body, so two instances of one project are
// separate domains on the bus.
type Claims struct {
	Identity string
	Operator string
	Role     string
	Scope    string
	Instance string
}

// Sign stamps msg with a fresh signed envelope for subject. The
// signature covers identity, subject, timestamps, nonce, delegation
// claims, and the body hash, so none of them can be altered or moved
// to another subject/body by a forwarder.
func (s *Signer) Sign(msg *nats.Msg, subject string, claims Claims, lifetime time.Duration) error {
	if claims.Identity == "" {
		claims.Identity = s.Identity
	}
	if claims.Identity != s.Identity {
		return fmt.Errorf("busid: signer %s cannot sign as %s", s.Identity, claims.Identity)
	}
	if lifetime <= 0 || lifetime > MaxEnvelopeLifetime {
		lifetime = 60 * time.Second
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	now := time.Now().UTC()
	ts, exp := now.Unix(), now.Add(lifetime).Unix()
	nonceHex := hex.EncodeToString(nonce)
	sig, err := s.kp.Sign(canonical(claims, subject, ts, exp, nonceHex, msg.Data))
	if err != nil {
		return err
	}
	if msg.Header == nil {
		msg.Header = nats.Header{}
	}
	msg.Header.Set(HeaderIdentity, claims.Identity)
	msg.Header.Set(HeaderTimestamp, strconv.FormatInt(ts, 10))
	msg.Header.Set(HeaderExpires, strconv.FormatInt(exp, 10))
	msg.Header.Set(HeaderNonce, nonceHex)
	msg.Header.Set(HeaderOperator, claims.Operator)
	msg.Header.Set(HeaderRole, claims.Role)
	msg.Header.Set(HeaderScope, claims.Scope)
	msg.Header.Set(HeaderInstance, claims.Instance)
	msg.Header.Set(HeaderSignature, base64.StdEncoding.EncodeToString(sig))
	return nil
}

func canonical(c Claims, subject string, ts, exp int64, nonce string, body []byte) []byte {
	sum := sha256.Sum256(body)
	fields := []string{
		"baseprog-bus-v1", c.Identity, subject,
		strconv.FormatInt(ts, 10), strconv.FormatInt(exp, 10), nonce,
		c.Operator, c.Role, c.Scope, c.Instance, hex.EncodeToString(sum[:]),
	}
	var b strings.Builder
	for _, field := range fields {
		fmt.Fprintf(&b, "%d:%s\n", len(field), field)
	}
	return []byte(b.String())
}

// Registry maps identity -> NKey public key. It holds public keys
// only and is safe to distribute to every verifier.
type Registry struct {
	Keys map[string]string `json:"keys"`
}

// LoadRegistry reads and validates the public-key registry file.
// Every known identity that must verify or be verified needs an
// entry; unknown identities and duplicate keys are rejected so one
// credential can never stand for two identities.
func LoadRegistry(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("busid: registry: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, fmt.Errorf("busid: registry invalid: %w", err)
	}
	if err := reg.Validate(); err != nil {
		return nil, err
	}
	return &reg, nil
}

// Validate checks registry shape without touching the filesystem.
func (r *Registry) Validate() error {
	if r == nil || len(r.Keys) == 0 {
		return errors.New("busid: registry is empty")
	}
	seen := map[string]string{}
	for id, pub := range r.Keys {
		if !KnownIdentity(id) {
			return fmt.Errorf("busid: registry has unknown identity %q", id)
		}
		if !nkeys.IsValidPublicKey(pub) || !strings.HasPrefix(pub, "U") {
			return fmt.Errorf("busid: registry key for %s is not a user public key", id)
		}
		if other, dup := seen[pub]; dup {
			return fmt.Errorf("busid: registry key shared by %s and %s", other, id)
		}
		seen[pub] = id
	}
	return nil
}

// Require returns an error naming every identity missing a key.
func (r *Registry) Require(identities ...string) error {
	var missing []string
	for _, id := range identities {
		if _, ok := r.Keys[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("busid: registry missing public keys for %s", strings.Join(missing, ", "))
	}
	return nil
}

// ReplayCache rejects a nonce seen before for the same identity
// until its envelope would have expired anyway.
type ReplayCache struct {
	mu          sync.Mutex
	seen        map[string]time.Time
	now         func() time.Time
	lastCleanup time.Time
}

const maxReplayEntries = 200000

func NewReplayCache() *ReplayCache {
	return &ReplayCache{seen: map[string]time.Time{}, now: time.Now}
}

func (c *ReplayCache) check(identity, nonce string, exp time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.lastCleanup.IsZero() || now.Sub(c.lastCleanup) >= time.Minute || len(c.seen) >= maxReplayEntries {
		for k, until := range c.seen {
			if now.After(until) {
				delete(c.seen, k)
			}
		}
		c.lastCleanup = now
	}
	key := identity + "\x00" + nonce
	if _, dup := c.seen[key]; dup {
		return errors.New("busid: replayed envelope")
	}
	if len(c.seen) >= maxReplayEntries {
		return errors.New("busid: replay cache full")
	}
	c.seen[key] = exp
	return nil
}

// Verifier verifies signed envelopes against the registry.
type Verifier struct {
	Registry *Registry
	Replay   *ReplayCache
	Now      func() time.Time
}

func NewVerifier(reg *Registry) *Verifier {
	return &Verifier{Registry: reg, Replay: NewReplayCache(), Now: time.Now}
}

// Clone returns a verifier with the same registry and clock but a
// fresh replay cache. Broadcast events are delivered once per
// subscription, so each subscription/recipient needs its own replay
// state; sharing one cache would make the second in-process
// subscriber reject a legitimate event as a replay.
func (v *Verifier) Clone() *Verifier {
	if v == nil {
		return nil
	}
	now := v.Now
	if now == nil {
		now = time.Now
	}
	return &Verifier{Registry: v.Registry, Replay: NewReplayCache(), Now: now}
}

// ValidateIdentityBundle rejects a mounted identity directory that
// contains any seed outside the allowed bundle. The app bundle must
// never contain the admin-panel or consumer seed, and the panel
// bundle must contain only its own seed, even if provisioning or a
// mount points at the wrong directory.
func ValidateIdentityBundle(dir string, allowed []string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("busid: identity bundle: %w", err)
	}
	allowedSet := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		allowedSet[id] = true
	}
	present := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".seed") {
			continue
		}
		id := strings.TrimSuffix(name, ".seed")
		if entry.IsDir() || !allowedSet[id] {
			return fmt.Errorf("busid: identity bundle contains unexpected seed %s", name)
		}
		present[id] = true
	}
	for _, id := range allowed {
		if !present[id] {
			return fmt.Errorf("busid: identity bundle missing %s.seed", id)
		}
	}
	return nil
}

// Verify checks the envelope on msg for the expected subject and
// returns its claims. Unsigned, expired, mis-signed, replayed, or
// unknown-identity messages are all rejected the same way.
func (v *Verifier) Verify(msg *nats.Msg, subject string) (Claims, error) {
	if v == nil || v.Registry == nil {
		return Claims{}, errors.New("busid: verifier not configured")
	}
	if msg == nil || msg.Header == nil {
		return Claims{}, errors.New("busid: unsigned message")
	}
	h := msg.Header
	claims := Claims{
		Identity: strings.TrimSpace(h.Get(HeaderIdentity)),
		Operator: strings.TrimSpace(h.Get(HeaderOperator)),
		Role:     strings.TrimSpace(h.Get(HeaderRole)),
		Scope:    strings.TrimSpace(h.Get(HeaderScope)),
		Instance: strings.TrimSpace(h.Get(HeaderInstance)),
	}
	pub, ok := v.Registry.Keys[claims.Identity]
	if !ok {
		return Claims{}, errors.New("busid: unknown or unsigned identity")
	}
	ts, err1 := strconv.ParseInt(h.Get(HeaderTimestamp), 10, 64)
	exp, err2 := strconv.ParseInt(h.Get(HeaderExpires), 10, 64)
	nonce := strings.TrimSpace(h.Get(HeaderNonce))
	sig, err3 := base64.StdEncoding.DecodeString(h.Get(HeaderSignature))
	if err1 != nil || err2 != nil || err3 != nil || len(nonce) != 32 ||
		len(sig) != 64 || len(claims.Identity) > 128 || len(claims.Operator) > 128 ||
		len(claims.Role) > 32 || len(claims.Scope) > 256 || len(claims.Instance) > 64 {
		return Claims{}, errors.New("busid: malformed envelope")
	}
	if _, err := hex.DecodeString(nonce); err != nil {
		return Claims{}, errors.New("busid: malformed envelope")
	}
	nowFn := v.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn().UTC()
	if exp <= ts || time.Duration(exp-ts)*time.Second > MaxEnvelopeLifetime ||
		now.Unix() > exp || ts > now.Add(30*time.Second).Unix() {
		return Claims{}, errors.New("busid: envelope expired or not yet valid")
	}
	kp, err := nkeys.FromPublicKey(pub)
	if err != nil {
		return Claims{}, errors.New("busid: registry key invalid")
	}
	if err := kp.Verify(canonical(claims, subject, ts, exp, nonce, msg.Data), sig); err != nil {
		return Claims{}, errors.New("busid: signature verification failed")
	}
	if v.Replay != nil {
		if err := v.Replay.check(claims.Identity, nonce, time.Unix(exp, 0).UTC()); err != nil {
			return Claims{}, err
		}
	}
	return claims, nil
}

// identityBodyFields are top-level JSON fields that claim an
// identity. In an effectful command they are rejected outright:
// identity comes from the credential, never the body
// (LAW-BASEPROG-INTERNAL-12). "owner" is deliberately absent: it is
// a data field of key/traffic records, not the caller's identity,
// and is authorized by the signed caller edge instead.
var identityBodyFields = []string{
	"operator", "operator_id", "actor", "identity", "from_service",
	"caller", "service_identity", "bus_identity", "role", "instance_id",
}

// RejectBodyIdentity rejects a JSON object body carrying any
// identity-claim field. Non-object bodies carry no claim.
func RejectBodyIdentity(body []byte) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil
	}
	for _, f := range identityBodyFields {
		if _, present := obj[f]; present {
			return fmt.Errorf("busid: identity field %q in body is forbidden", f)
		}
	}
	return nil
}

// ConnectOptions builds the authenticated, TLS-pinned connection
// options for one identity. Plaintext nats:// is accepted only for
// a loopback address with the explicit development override;
// anything else must be tls:// with a CA file that pins the bus.
func ConnectOptions(identity string, signer *Signer, rawURL, caFile string, allowPlaintextLoopback bool) ([]nats.Option, error) {
	if signer == nil {
		return nil, errors.New("busid: signer not configured")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(u.Host, ",;") {
		return nil, fmt.Errorf("busid: invalid NATS URL")
	}
	opts := []nats.Option{nats.Name("baseprog-" + identity), signer.NATSOption()}
	switch u.Scheme {
	case "tls":
		if caFile == "" {
			return nil, errors.New("busid: tls bus requires a CA file (BASEPROG_BUS_TLS_CA_FILE)")
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("busid: bus CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("busid: bus CA file has no valid certificate")
		}
		host, _, _ := net.SplitHostPort(u.Host)
		if host == "" {
			host = u.Hostname()
		}
		opts = append(opts, nats.Secure(&tls.Config{RootCAs: pool, ServerName: host, MinVersion: tls.VersionTLS12}))
	case "nats":
		host := u.Hostname()
		ip := net.ParseIP(host)
		loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
		if !allowPlaintextLoopback || !loopback {
			return nil, errors.New("busid: plaintext bus connection forbidden outside explicit loopback development override")
		}
	default:
		return nil, fmt.Errorf("busid: unsupported NATS URL scheme %q", u.Scheme)
	}
	return opts, nil
}
