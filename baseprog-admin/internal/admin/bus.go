package admin

// Bus identity for the panel (LAW-BASEPROG-INTERNAL-12). This is the
// panel-side copy of the signed-envelope wire contract whose
// normative implementation is baseProg's internal/platform/busid;
// the panel is a separate Go module and deliberately imports nothing
// from baseProg, so the contract (header names, canonical string,
// registry shape) is duplicated here and pinned by tests on both
// sides. The panel connects as the admin-panel identity with its
// own NKey seed; there is no shared admin/internal token. Operator
// and role travel only inside the signed delegation claims minted
// from the authenticated panel session, never in the body.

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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

const panelIdentity = "admin-panel"

// knownIdentities is the exact public-key registry the panel
// accepts. An extra identity in registry.json is drift, not a new
// trusted publisher, until the edge registry and law name it.
var knownIdentities = []string{
	"platform", "traffic", "admin-panel", "creatorbot",
	"currency", "news", "movies", "music", "jokes", "fortune",
	"weather", "dictionary", "translation", "telegram", "cdn", "chart",
	"nil", "stt", "toolkit", "validation", "links",
}

// validRegistryIdentity accepts the built-in identities plus
// registered consumer project instance identities
// ("<project>--<instance>") from the nil project registry config.
func validRegistryIdentity(id string) bool {
	for _, known := range knownIdentities {
		if id == known {
			return true
		}
	}
	parts := strings.Split(id, "--")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		// No "--" inside a part and no leading/trailing hyphen
		// (round 4): the credential identity stays unambiguous.
		if part == "" || len(part) > 64 ||
			strings.HasPrefix(part, "-") || strings.HasSuffix(part, "-") {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}

const maxReplayEntries = 200000

const (
	headerIdentity  = "X-Bus-Identity"
	headerTimestamp = "X-Bus-Timestamp"
	headerExpires   = "X-Bus-Expires"
	headerNonce     = "X-Bus-Nonce"
	headerOperator  = "X-Bus-Operator"
	headerRole      = "X-Bus-Role"
	headerScope     = "X-Bus-Scope"
	headerInstance  = "X-Bus-Instance"
	headerSignature = "X-Bus-Signature"
)

// BusIdentity is the panel's credential plus the public-key
// registry it verifies replies and events against.
type BusIdentity struct {
	kp          nkeys.KeyPair
	registry    map[string]string
	mu          sync.Mutex
	seen        map[string]time.Time
	lastCleanup time.Time
}

// LoadBusIdentity reads the panel bundle: <dir>/admin-panel.seed
// (0600) and <dir>/registry.json (or registryPath when set). Any
// other seed in the bundle is rejected, so mounting the whole
// provisioning directory into the panel fails closed.
func LoadBusIdentity(dir, registryPath string) (*BusIdentity, error) {
	if dir == "" {
		return nil, errors.New("BASEPROG_BUS_IDENTITY_DIR is required: the panel connects only with its own bus credential")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("bus identity bundle: %w", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".seed") && entry.Name() != panelIdentity+".seed" {
			return nil, fmt.Errorf("bus identity bundle contains unexpected seed %s", entry.Name())
		}
	}
	seedPath := filepath.Join(dir, panelIdentity+".seed")
	info, err := os.Stat(seedPath)
	if err != nil {
		return nil, fmt.Errorf("bus identity credential: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("bus identity credential file must not be group/world accessible")
	}
	raw, err := os.ReadFile(seedPath)
	if err != nil {
		return nil, err
	}
	kp, err := nkeys.FromSeed([]byte(strings.TrimSpace(string(raw))))
	if err != nil {
		return nil, errors.New("bus identity seed invalid")
	}
	if registryPath == "" {
		registryPath = filepath.Join(dir, "registry.json")
	}
	rawReg, err := os.ReadFile(registryPath)
	if err != nil {
		return nil, fmt.Errorf("bus registry: %w", err)
	}
	var reg struct {
		Keys map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(rawReg, &reg); err != nil || len(reg.Keys) < len(knownIdentities) {
		return nil, errors.New("bus registry invalid or incomplete")
	}
	for id := range reg.Keys {
		if !validRegistryIdentity(id) {
			return nil, fmt.Errorf("bus registry has unknown identity %q", id)
		}
	}
	for _, id := range knownIdentities {
		if _, ok := reg.Keys[id]; !ok {
			return nil, fmt.Errorf("bus registry missing identity %s", id)
		}
	}
	pub, err := kp.PublicKey()
	if err != nil || reg.Keys[panelIdentity] != pub {
		return nil, errors.New("bus identity seed does not match registry public key")
	}
	seen := map[string]string{}
	for id, key := range reg.Keys {
		if !nkeys.IsValidPublicKey(key) || !strings.HasPrefix(key, "U") {
			return nil, fmt.Errorf("bus registry key for %s invalid", id)
		}
		if other, dup := seen[key]; dup {
			return nil, fmt.Errorf("bus registry key shared by %s and %s", other, id)
		}
		seen[key] = id
	}
	return &BusIdentity{kp: kp, registry: reg.Keys, seen: map[string]time.Time{}}, nil
}

// ConnectOptions builds the authenticated, TLS-pinned options.
// Plaintext is loopback-development only, with the explicit override.
func (b *BusIdentity) ConnectOptions(rawURL, caFile string, allowPlaintextLoopback bool) ([]nats.Option, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(u.Host, ",;") {
		return nil, errors.New("invalid NATS URL")
	}
	pub, _ := b.kp.PublicKey()
	opts := []nats.Option{
		nats.Name("baseprog-admin"),
		nats.Nkey(pub, func(nonce []byte) ([]byte, error) { return b.kp.Sign(nonce) }),
	}
	switch u.Scheme {
	case "tls":
		if caFile == "" {
			return nil, errors.New("tls bus requires a CA file (BASEPROG_BUS_TLS_CA_FILE)")
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("bus CA file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("bus CA file has no valid certificate")
		}
		opts = append(opts, nats.Secure(&tls.Config{RootCAs: pool, ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}))
	case "nats":
		host := u.Hostname()
		ip := net.ParseIP(host)
		if !allowPlaintextLoopback || !(host == "localhost" || (ip != nil && ip.IsLoopback())) {
			return nil, errors.New("plaintext bus connection forbidden outside explicit loopback development override")
		}
	default:
		return nil, fmt.Errorf("unsupported NATS URL scheme %q", u.Scheme)
	}
	return opts, nil
}

func canonical(identity, subject string, ts, exp int64, nonce, operator, role, scope, instance string, body []byte) []byte {
	sum := sha256.Sum256(body)
	fields := []string{
		"baseprog-bus-v1", identity, subject,
		strconv.FormatInt(ts, 10), strconv.FormatInt(exp, 10), nonce,
		operator, role, scope, instance, hex.EncodeToString(sum[:]),
	}
	var b strings.Builder
	for _, field := range fields {
		fmt.Fprintf(&b, "%d:%s\n", len(field), field)
	}
	return []byte(b.String())
}

// sign stamps msg with the panel's signed delegation envelope.
// A nil admin subject is refused here (round 4): it must go
// through signScoped with scope nil.admin:<project> and a
// registered instance (Client.NilAdmin), never with the general
// subject-as-scope and an empty instance.
func (b *BusIdentity) sign(msg *nats.Msg, subject, operator, role string) error {
	if strings.HasPrefix(subject, "svc.v1.nil.admin.") {
		return errors.New("nil admin requires project scope and instance: use NilAdmin")
	}
	return b.signScoped(msg, subject, operator, role, subject, "")
}

// signScoped stamps a delegation with an explicit scope and instance.
// Nil admin calls use scope "nil.admin:<project>" and the registered
// instance inside the signed envelope, never in the body.
func (b *BusIdentity) signScoped(msg *nats.Msg, subject, operator, role, scope, instance string) error {
	// An empty instance is never signed for nil admin (round 4):
	// the server wiring rejects it, so the panel refuses to mint
	// such an envelope at all, and the scope must name the project.
	if strings.HasPrefix(subject, "svc.v1.nil.admin.") ||
		strings.HasPrefix(scope, "nil.admin:") {
		project := strings.TrimPrefix(scope, "nil.admin:")
		if instance == "" || project == "" || project == scope ||
			strings.Contains(project, "--") || strings.Contains(instance, "--") {
			return errors.New("nil admin signing requires nil.admin:<project> scope and a non-empty instance")
		}
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	now := time.Now().UTC()
	ts, exp := now.Unix(), now.Add(time.Minute).Unix()
	nonceHex := hex.EncodeToString(nonce)
	sig, err := b.kp.Sign(canonical(panelIdentity, subject, ts, exp, nonceHex, operator, role, scope, instance, msg.Data))
	if err != nil {
		return err
	}
	if msg.Header == nil {
		msg.Header = nats.Header{}
	}
	msg.Header.Set(headerIdentity, panelIdentity)
	msg.Header.Set(headerTimestamp, strconv.FormatInt(ts, 10))
	msg.Header.Set(headerExpires, strconv.FormatInt(exp, 10))
	msg.Header.Set(headerNonce, nonceHex)
	msg.Header.Set(headerOperator, operator)
	msg.Header.Set(headerRole, role)
	msg.Header.Set(headerScope, scope)
	msg.Header.Set(headerInstance, instance)
	msg.Header.Set(headerSignature, base64.StdEncoding.EncodeToString(sig))
	return nil
}

// verify checks a reply/event envelope and returns the sender
// identity. Unsigned, forged, expired, or replayed messages fail.
func (b *BusIdentity) verify(msg *nats.Msg, subject string) (string, error) {
	if msg == nil || msg.Header == nil {
		return "", errors.New("unsigned bus message")
	}
	h := msg.Header
	identity := strings.TrimSpace(h.Get(headerIdentity))
	pub, ok := b.registry[identity]
	if !ok {
		return "", errors.New("unknown or unsigned bus identity")
	}
	ts, err1 := strconv.ParseInt(h.Get(headerTimestamp), 10, 64)
	exp, err2 := strconv.ParseInt(h.Get(headerExpires), 10, 64)
	nonce := strings.TrimSpace(h.Get(headerNonce))
	sig, err3 := base64.StdEncoding.DecodeString(h.Get(headerSignature))
	operator := strings.TrimSpace(h.Get(headerOperator))
	role := strings.TrimSpace(h.Get(headerRole))
	scope := strings.TrimSpace(h.Get(headerScope))
	instance := strings.TrimSpace(h.Get(headerInstance))
	if err1 != nil || err2 != nil || err3 != nil || len(nonce) != 32 ||
		len(sig) != 64 || len(identity) > 64 || len(operator) > 128 ||
		len(role) > 32 || len(scope) > 256 || len(instance) > 64 {
		return "", errors.New("malformed bus envelope")
	}
	if _, err := hex.DecodeString(nonce); err != nil {
		return "", errors.New("malformed bus envelope")
	}
	now := time.Now().UTC()
	if exp <= ts || exp-ts > 300 || now.Unix() > exp || ts > now.Add(30*time.Second).Unix() {
		return "", errors.New("bus envelope expired or not yet valid")
	}
	kp, err := nkeys.FromPublicKey(pub)
	if err != nil {
		return "", errors.New("bus registry key invalid")
	}
	claims := canonical(identity, subject, ts, exp, nonce, operator, role, scope, instance, msg.Data)
	if err := kp.Verify(claims, sig); err != nil {
		return "", errors.New("bus signature verification failed")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lastCleanup.IsZero() || now.Sub(b.lastCleanup) >= time.Minute || len(b.seen) >= maxReplayEntries {
		for k, until := range b.seen {
			if now.After(until) {
				delete(b.seen, k)
			}
		}
		b.lastCleanup = now
	}
	key := identity + "\x00" + nonce
	if _, dup := b.seen[key]; dup {
		return "", errors.New("replayed bus envelope")
	}
	if len(b.seen) >= maxReplayEntries {
		return "", errors.New("bus replay cache full")
	}
	b.seen[key] = time.Unix(exp, 0).UTC()
	return identity, nil
}
