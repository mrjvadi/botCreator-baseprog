package nilagent

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// External confirmation (LAW-BASEPROG-NIL-09, round 2): every change or
// sensitive tool/command/manifest-approval/shared-promotion, on every
// path (Chat, RunCommand, Telegram, admin), requires a one-time signed
// proof minted OUTSIDE the agent. The private key lives in the panel /
// second channel (ExternalConfirmer); this service only holds the
// public verifier key, so neither the model, a tool, a chat message,
// nor a bool in any body can mint or forge a confirmation. A proof is
// bound to project, instance, actor, the tool/command action, and the
// canonical arguments hash (for a tool: its arguments plus the full
// tool-definition hash, including implementation id and code
// version, and the manifest hash; see ToolConfirmArgs), expires in
// 2 minutes (the cap is checked in verify, round 4), and is
// consumed exactly once. A proof minted
// for one instance never executes on another instance of the project.

const confirmLifetime = 2 * time.Minute

// ExternalConfirmer is the outside-the-agent confirmation minter. It is
// never handed to the model or to a tool; the panel/second channel
// builds the confirmation text from the record and mints after the
// owner approves there.
type ExternalConfirmer struct {
	priv ed25519.PrivateKey
}

// NewExternalConfirmer creates a confirmer and returns the public key
// to configure on the service (SetConfirmationVerifier / env
// BASEPROG_NIL_CONFIRM_PUBKEY). In production the private key is loaded
// from the panel's secret store, never from this repo.
func NewExternalConfirmer() (*ExternalConfirmer, ed25519.PublicKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	return &ExternalConfirmer{priv: priv}, pub, nil
}

// ExternalConfirmerFromSeed loads the confirmer private key from a
// 32-byte seed held outside the agent (panel secret store).
func ExternalConfirmerFromSeed(seed []byte) (*ExternalConfirmer, ed25519.PublicKey, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, nil, wrapSentinel(ErrBadRequest, "confirmation seed must be 32 bytes")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return &ExternalConfirmer{priv: priv}, priv.Public().(ed25519.PublicKey), nil
}

func argsHash(args string) string {
	sum := sha256.Sum256([]byte(args))
	return hex.EncodeToString(sum[:])
}

// CanonicalToolArgs is the canonical argument string a confirmation for
// a tool call is bound to.
func CanonicalToolArgs(args map[string]string) string {
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%d:%s=%d:%s;", len(k), k, len(args[k]), args[k])
	}
	return b.String()
}

func confirmPayload(projectID, instanceID, actor, action, args, nonce string, expires int64) []byte {
	fields := []string{"nil-confirm-v2", projectID, instanceID, actor, action, argsHash(args), nonce, strconv.FormatInt(expires, 10)}
	var b strings.Builder
	for _, f := range fields {
		fmt.Fprintf(&b, "%d:%s\n", len(f), f)
	}
	return []byte(b.String())
}

// Mint creates one signed one-time proof for exactly this identity,
// action, and arguments.
func (c *ExternalConfirmer) Mint(id Identity, action, args string) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	nonce := hex.EncodeToString(raw)
	expires := time.Now().Add(confirmLifetime).Unix()
	payload := confirmPayload(id.ProjectID, id.InstanceID, actorOf(id), action, args, nonce, expires)
	sig := ed25519.Sign(c.priv, payload)
	return strings.Join([]string{
		nonce, strconv.FormatInt(expires, 10),
		base64.RawURLEncoding.EncodeToString(sig),
	}, ".")
}

// confirmVerifier verifies proofs and remembers consumed nonces.
type confirmVerifier struct {
	mu   sync.Mutex
	pub  ed25519.PublicKey
	used map[string]time.Time
}

func (v *confirmVerifier) setPub(pub ed25519.PublicKey) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.pub = append(ed25519.PublicKey(nil), pub...)
}

// verify checks a proof without consuming it (consume=false) or checks
// and burns the nonce exactly once (consume=true). No verifier key
// configured means fail-closed: change/sensitive never runs.
func (v *confirmVerifier) verify(id Identity, proof, action, args string, consume bool) error {
	if proof == "" {
		return ErrConfirm
	}
	parts := strings.Split(proof, ".")
	if len(parts) != 3 {
		return ErrConfirm
	}
	expires, err := strconv.ParseInt(parts[1], 10, 64)
	nowUnix := time.Now().Unix()
	// Lifetime cap is enforced here in verify, not only in Mint
	// (round 4): an expired proof, and a proof expiring far in the
	// future (10 years, or any future beyond the short lifetime
	// plus a small clock skew), is rejected even when its signature
	// is valid. Minting outside the agent does not widen the cap.
	if err != nil || nowUnix > expires ||
		expires-nowUnix > int64(confirmLifetime/time.Second)+30 {
		return ErrConfirm
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return ErrConfirm
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.pub) != ed25519.PublicKeySize {
		return ErrConfirm
	}
	payload := confirmPayload(id.ProjectID, id.InstanceID, actorOf(id), action, args, parts[0], expires)
	if !ed25519.Verify(v.pub, payload, sig) {
		return ErrConfirm
	}
	if v.used == nil {
		v.used = map[string]time.Time{}
	}
	// Prune expired nonces so the used set stays bounded.
	now := time.Now()
	for n, exp := range v.used {
		if now.After(exp) {
			delete(v.used, n)
		}
	}
	if _, replay := v.used[parts[0]]; replay {
		return ErrConfirm
	}
	if consume {
		v.used[parts[0]] = time.Unix(expires, 0)
	}
	return nil
}

// ToolConfirmArgs is the exact argument string an external confirmer
// mints a tool proof over: canonical call arguments bound to the full
// tool definition hash (name, description, schema, cost class, risk,
// time/output caps, implementation id and code version) and, for a
// manifest tool, the full manifest hash.
// Changing any definition field or the manifest invalidates the proof.
func ToolConfirmArgs(t Tool, args map[string]string, manifestHash string) string {
	return CanonicalToolArgs(args) + "\x00tooldef:" + ToolDefinitionHash(t) +
		"\x00manifest:" + manifestHash
}

// CommandConfirmArgs binds a command proof to the catalog command
// definition (name and risk) plus its arguments.
func CommandConfirmArgs(name, args string) string {
	risk := ""
	if cmd, ok := findCommand(name); ok {
		risk = cmd.Risk
	}
	return "command:" + name + "\x00risk:" + risk + "\x00args:" + args
}

// SharedConfirmArgs binds a shared-promotion proof (and the origin
// consent proof) to the exact record content being promoted, so
// editing the record after approval invalidates both proofs.
func SharedConfirmArgs(rec Record) string {
	return rec.ID + "\x00content:" + argsHash(rec.ProjectID+"\x00"+rec.InstanceID+"\x00"+
		rec.Kind+"\x00"+rec.OwnerRef+"\x00"+rec.Text)
}

// PolicyExportConfirmArgs binds a live-policy-export proof to the
// export version and the hash of all three owner sections.
func PolicyExportConfirmArgs(p Policy) string {
	return "version:" + strconv.FormatInt(p.Version, 10) + "\x00hash:" + PolicyExportHash(p)
}

// PolicyExportHash is the strong hash of the three owner sections.
func PolicyExportHash(p Policy) string {
	return argsHash(p.Rules + "\x00" + p.LearningGuide + "\x00" + p.ReviewGuide)
}

// SetConfirmationVerifier installs the outside confirmer's public key.
// Without it every change/sensitive action fails closed.
func (s *Service) SetConfirmationVerifier(pub ed25519.PublicKey) {
	s.confirms.setPub(pub)
}

// ParseConfirmPubKey decodes a base64 ed25519 public key from env/secret
// configuration (BASEPROG_NIL_CONFIRM_PUBKEY), never from this repo.
func ParseConfirmPubKey(raw string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, wrapSentinel(ErrBadRequest, "confirmation public key must be base64 32 bytes")
	}
	return ed25519.PublicKey(b), nil
}

// requireConfirm enforces the risk gate shared by every path: read
// needs nothing, change and sensitive need a valid external proof, and
// sensitive never runs in a group.
func (s *Service) requireConfirm(id Identity, risk, action, args, proof string, inGroup, consume bool) error {
	switch risk {
	case RiskRead:
		return nil
	case RiskChange:
		return s.confirms.verify(id, proof, action, args, consume)
	case RiskSensitive:
		if inGroup {
			return ErrConfirm
		}
		return s.confirms.verify(id, proof, action, args, consume)
	}
	return wrapSentinel(ErrBadRequest, "unknown risk %s", risk)
}
