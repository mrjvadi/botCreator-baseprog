package nilagent

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"sync"
	"time"
)

// Provider is a model provider record. The API key is sealed
// (AES-256-GCM, labelled by place+kind), write-only, and never reaches
// the consumer: only HasKey is visible, and the key appears in no
// response, error, log, audit, model context, tool, or output file.
type Provider struct {
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // chat|image|speech|transcribe|vision
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasKey    bool   `json:"has_key"`
	sealedKey string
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

func costMicroUSD(tokens int64) int64 { return tokens * PricePer1kTokensMicroUSD / 1000 }

type providerStore struct {
	mu        sync.Mutex
	sealKey   []byte // 32 bytes, from operator config; never logged
	providers map[string]*Provider
	breaker   map[string]time.Time // provider quota breaker until
}

func newProviderStore(sealKey []byte) *providerStore {
	if len(sealKey) != 32 {
		// Local fake-data default so the simulator runs; production
		// must inject the real seal key or startup fails there.
		sealKey = make([]byte, 32)
		copy(sealKey, []byte("local-fake-seal-key-not-real!!"))
	}
	return &providerStore{sealKey: sealKey, providers: map[string]*Provider{}, breaker: map[string]time.Time{}}
}

func (p *providerStore) seal(label, plaintext string) (string, error) {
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
// Changing base_url or kind of a provider that has a key requires
// re-entering the key (fail-closed against key exfiltration by URL).
func (p *providerStore) PutProvider(id Identity, prov Provider, apiKey string) (Provider, error) {
	if prov.Name == "" || prov.Kind == "" {
		return Provider{}, ErrBadRequest
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	k := key(id.ProjectID, prov.Name)
	if cur, ok := p.providers[k]; ok && cur.HasKey && apiKey == "" &&
		(cur.BaseURL != prov.BaseURL || cur.Kind != prov.Kind) {
		return Provider{}, wrapSentinel(ErrBadRequest, "changing provider url/kind requires re-entering the key")
	}
	prov.ProjectID = id.ProjectID
	if apiKey != "" {
		sealed, err := p.seal("nil/provider/"+id.ProjectID+"/"+prov.Kind, apiKey)
		if err != nil {
			return Provider{}, err
		}
		prov.sealedKey = sealed
		prov.HasKey = true
	} else if cur, ok := p.providers[k]; ok {
		prov.sealedKey, prov.HasKey = cur.sealedKey, cur.HasKey
	}
	cp := prov
	p.providers[k] = &cp
	return publicProvider(cp), nil
}

func publicProvider(p Provider) Provider { p.sealedKey = ""; return p }

func (p *providerStore) ListProviders(id Identity) []Provider {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []Provider
	for _, prov := range p.providers {
		if prov.ProjectID == id.ProjectID {
			out = append(out, publicProvider(*prov))
		}
	}
	return out
}
