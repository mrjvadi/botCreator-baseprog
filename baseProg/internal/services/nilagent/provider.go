package nilagent

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"math"
	"strings"
	"sync"
	"time"
)

// Provider is a model provider record. The API key is sealed
// (AES-256-GCM, labelled by place+kind), write-only, and never reaches
// the consumer: only HasKey is visible, and the key appears in no
// response, error, log, audit, model context, tool, or output file.
type Provider struct {
	ProjectID  string `json:"project_id"`
	InstanceID string `json:"instance_id,omitempty"`
	Name       string `json:"name"`
	Kind       string `json:"kind"` // chat|image|speech|transcribe|vision
	BaseURL    string `json:"base_url"`
	Model      string `json:"model"`
	HasKey     bool   `json:"has_key"`
	sealedKey  string
}

// ModelClient is the provider client boundary. The real client holds
// the sealed key inside this layer only; tests use FakeModel.
type ModelClient interface {
	Chat(ctx context.Context, systemPrompt, userText string, toolNames []string) (ModelReply, error)
}

type ModelReply struct {
	Text         string
	ToolsUsed    []string
	InputTokens  int64
	OutputTokens int64
}

// FakeModel is the deterministic test/simulator model. No real
// provider, key, or network is involved.
type FakeModel struct {
	mu    sync.Mutex
	Calls int
}

func (f *FakeModel) Chat(_ context.Context, _, userText string, toolNames []string) (ModelReply, error) {
	f.mu.Lock()
	f.Calls++
	f.mu.Unlock()
	text := "fake-reply: " + strings.TrimSpace(userText)
	return ModelReply{
		Text:         text,
		InputTokens:  int64(len(userText)/4 + 10),
		OutputTokens: int64(len(text)/4 + 5),
	}, nil
}

// PricePer1kTokensMicroUSD is the fixed in-source model price used for
// cost accounting. Subscription price is fixed TON in source and local
// currency is display-only; raw keys/model pass-through are never sold.
const PricePer1kTokensMicroUSD = 2000

// costMicroUSD converts tokens to micro-USD with overflow-safe
// arithmetic: a huge token count saturates at MaxInt64 (over every
// cap, so quota refuses/caps it) instead of wrapping negative.
func costMicroUSD(tokens int64) int64 {
	if tokens <= 0 {
		return 0
	}
	// tokens * 2000 / 1000 == tokens * 2, computed without overflow.
	if tokens > math.MaxInt64/2 {
		return math.MaxInt64
	}
	return tokens * (PricePer1kTokensMicroUSD / 1000) // exact: 2000/1000 = 2
}

type providerStore struct {
	mu        sync.Mutex
	sealKey   []byte // 32 bytes, from operator config; never logged
	providers map[string]*Provider
	breaker   map[string]time.Time // provider quota breaker until
	// validateIdentity is the service registry check (registered
	// project, non-empty registered instance) enforced inside
	// PutProvider itself (round 4), not only by its callers.
	validateIdentity func(Identity) error
}

// newProviderStore takes the seal key only from env/secret outside the
// repo (wiring reads BASEPROG_NIL_SEAL_KEY). There is no default seal
// key in source: without a valid 32-byte key, sealing a provider key
// is refused, and production startup fails in the wiring.
func newProviderStore(sealKey []byte) *providerStore {
	if len(sealKey) != 32 {
		sealKey = nil
	}
	return &providerStore{sealKey: sealKey, providers: map[string]*Provider{}, breaker: map[string]time.Time{}}
}

// ParseSealKey decodes a base64 32-byte seal key from env/secret.
func ParseSealKey(raw string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(b) != 32 {
		return nil, wrapSentinel(ErrBadRequest, "seal key must be base64 32 bytes")
	}
	return b, nil
}

func (p *providerStore) seal(label, plaintext string) (string, error) {
	if len(p.sealKey) != 32 {
		return "", ErrSealKey
	}
	block, err := aes.NewCipher(p.sealKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(label))
	return base64.StdEncoding.EncodeToString(ct), nil
}

// PutProvider stores a provider; a non-empty key is sealed write-only.
// Changing base_url or kind of a provider that has a sealed key
// requires re-entering the key (fail-closed against key exfiltration
// by URL) in every update, including after an intermediate no-key
// update with the same URL/kind: the gate keys on the real sealed
// record, never on a stored has_key flag an intermediate update could
// clear, and the sealed key never stays on a new URL/kind record.
// Provider management requires the explicit admin scope.
func (p *providerStore) PutProvider(id Identity, prov Provider, apiKey string) (Provider, error) {
	if !id.Has(ScopeAdmin) {
		return Provider{}, ErrForbidden
	}
	// Internal project+instance guard (round 4): a ghost
	// (unregistered) project, an empty instance, an unregistered
	// instance of a config project, or a body project/instance
	// disagreeing with the identity is rejected here, inside the
	// function, even when a caller forgot to check.
	if id.ProjectID == "" || id.InstanceID == "" {
		return Provider{}, ErrForbidden
	}
	if prov.ProjectID != "" && prov.ProjectID != id.ProjectID {
		return Provider{}, ErrBodyIdentity
	}
	if prov.InstanceID != "" && prov.InstanceID != id.InstanceID {
		return Provider{}, ErrBodyIdentity
	}
	if p.validateIdentity == nil {
		return Provider{}, ErrForbidden
	}
	if err := p.validateIdentity(id); err != nil {
		return Provider{}, err
	}
	if prov.Name == "" || prov.Kind == "" {
		return Provider{}, ErrBadRequest
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	k := key(id.ProjectID, id.InstanceID, prov.Name)
	cur, exists := p.providers[k]
	if exists && cur.sealedKey != "" && apiKey == "" &&
		(cur.BaseURL != prov.BaseURL || cur.Kind != prov.Kind) {
		return Provider{}, wrapSentinel(ErrBadRequest, "changing provider url/kind requires re-entering the key")
	}
	prov.ProjectID = id.ProjectID
	prov.InstanceID = id.InstanceID
	// has_key is server-derived only; a client-sent value is ignored.
	prov.HasKey = false
	prov.sealedKey = ""
	if apiKey != "" {
		sealed, err := p.seal("nil/provider/"+id.ProjectID+"/"+id.InstanceID+"/"+prov.Kind, apiKey)
		if err != nil {
			return Provider{}, err
		}
		prov.sealedKey = sealed
	} else if exists && cur.BaseURL == prov.BaseURL && cur.Kind == prov.Kind {
		// Same URL and kind: the sealed key carries over, and the
		// stored record keeps has_key derived from it.
		prov.sealedKey = cur.sealedKey
	}
	prov.HasKey = prov.sealedKey != ""
	cp := prov
	p.providers[k] = &cp
	return publicProvider(cp), nil
}

// publicProvider derives has_key only from the real sealed record.
func publicProvider(p Provider) Provider {
	p.HasKey = p.sealedKey != ""
	p.sealedKey = ""
	return p
}

func (p *providerStore) ListProviders(id Identity) []Provider {
	if !id.Has(ScopeAdmin) && !id.Has(ScopeRead) {
		return nil
	}
	if p.validateIdentity != nil && p.validateIdentity(id) != nil {
		// Round 6: a fabricated instance lists nothing.
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []Provider
	for _, prov := range p.providers {
		if prov.ProjectID == id.ProjectID && prov.InstanceID == id.InstanceID {
			out = append(out, publicProvider(*prov))
		}
	}
	return out
}
