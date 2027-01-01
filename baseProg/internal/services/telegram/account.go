package telegram

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Account/lease section core (TELEGRAM-09..16). This wave builds the
// state machine with test data only: real telegram accounts, MTProto
// wiring and real handover stay blocked until owner decisions 1
// (reject vs queue) and 2 (session sanitization method + proof).
// Consumers only ever receive an authorized result (lease status);
// credential/session material is sealed at rest, opened only inside
// this section, and never appears in results, audit or logs.

var (
	ErrAccountExists      = errors.New("telegram: account already registered")
	ErrAccountNotFound    = errors.New("telegram: account not found")
	ErrLeaseHeld          = errors.New("telegram: account already leased")
	ErrLeaseNotHeld       = errors.New("telegram: no active lease for holder")
	ErrLeaseExpired       = errors.New("telegram: lease expired")
	ErrInvalidTransition  = errors.New("telegram: invalid lease transition")
	ErrSanitizationProof  = errors.New("telegram: session sanitization proof required before handover")
	ErrRealAccountBlocked = errors.New("telegram: real accounts blocked until owner decisions")
)

type leaseState string

const (
	leaseFree      leaseState = "free"
	leaseReserved  leaseState = "reserved"
	leaseDelivered leaseState = "delivered"
)

type accountRecord struct {
	id             string
	sealed         []byte // AES-GCM sealed credential/session, never plaintext
	testOnly       bool
	state          leaseState
	holder         string // credential owner of the lease holder
	leaseStart     time.Time
	leaseEnd       time.Time // zero = exclusive until release
	sanitizedFor   string    // holder the session was sanitized for
	sanitizeActor  string    // who performed the sanitization
	sanitizeMethod string    // approved method used (owner decision 2)
	sanitizeProof  string    // proof reference recorded for the audit
	everLeased     bool
}

// LeaseResult is the only consumer-visible outcome: no credential,
// no session, no trace of a previous holder.
type LeaseResult struct {
	AccountID string    `json:"account_id"`
	Holder    string    `json:"holder"`
	State     string    `json:"state"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end,omitempty"`
}

type auditEntry struct {
	At        time.Time
	AccountID string
	Action    string // register|reserve|deliver|renew|cancel|expire|release|sanitize
	Holder    string
	// Sanitize-only: who did it, by which method, with what proof
	// reference. A bare flag is not sanitization evidence.
	Actor  string
	Method string
	Proof  string
}

type accountSection struct {
	mu       sync.Mutex
	key      []byte // sealing key, injected from env by main; nil = test key generated in-memory
	accounts map[string]*accountRecord
	audit    []auditEntry
	now      func() time.Time
}

func newAccountSection(key []byte) *accountSection {
	if len(key) != 32 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	return &accountSection{key: key, accounts: map[string]*accountRecord{}, now: time.Now}
}

func (s *accountSection) seal(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// openSealed is internal-only: the plaintext never leaves this
// section and is never returned to a consumer.
func (s *accountSection) openSealed(sealed []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, fmt.Errorf("telegram: sealed credential corrupt")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

func (s *accountSection) auditLocked(id, action, holder string) {
	s.audit = append(s.audit, auditEntry{At: s.now().UTC(), AccountID: id, Action: action, Holder: holder})
}

// RegisterTestAccount registers a fake/test account. Real accounts
// are refused in this wave.
func (s *accountSection) RegisterTestAccount(id string, credential []byte) error {
	return s.register(id, credential, true)
}

// RegisterRealAccount is explicitly blocked until owner decisions.
func (s *accountSection) RegisterRealAccount(id string, credential []byte) error {
	return ErrRealAccountBlocked
}

func (s *accountSection) register(id string, credential []byte, testOnly bool) error {
	if id == "" || len(credential) == 0 {
		return fmt.Errorf("%w: account id and credential required", ErrInvalidTransition)
	}
	sealed, err := s.seal(credential)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[id]; ok {
		return ErrAccountExists
	}
	s.accounts[id] = &accountRecord{id: id, sealed: sealed, testOnly: testOnly, state: leaseFree}
	s.auditLocked(id, "register", "")
	return nil
}

// expireLocked auto-releases a timed lease past its end.
func (s *accountSection) expireLocked(rec *accountRecord) {
	if rec.state != leaseFree && !rec.leaseEnd.IsZero() && !s.now().Before(rec.leaseEnd) {
		holder := rec.holder
		rec.state, rec.holder, rec.sanitizedFor = leaseFree, "", ""
		rec.sanitizeActor, rec.sanitizeMethod, rec.sanitizeProof = "", "", ""
		rec.leaseStart, rec.leaseEnd = time.Time{}, time.Time{}
		s.auditLocked(rec.id, "expire", holder)
	}
}

// Reserve takes an exclusive lease for holder (identity from the
// caller's credential, never a body field). A second concurrent
// request is rejected by default until the owner decides reject vs
// queue. duration zero = exclusive until release; positive = timed.
func (s *accountSection) Reserve(id, holder string, duration time.Duration) (LeaseResult, error) {
	if duration < 0 {
		// A negative duration is invalid, never an endless
		// exclusive lease (round 2).
		return LeaseResult{}, fmt.Errorf("%w: lease duration must not be negative", ErrInvalidTransition)
	}
	if strings.TrimSpace(holder) == "" {
		return LeaseResult{}, fmt.Errorf("%w: holder identity required", ErrInvalidTransition)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return LeaseResult{}, ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state != leaseFree {
		return LeaseResult{}, ErrLeaseHeld
	}
	if rec.everLeased && rec.sanitizedFor != holder {
		return LeaseResult{}, ErrSanitizationProof
	}
	now := s.now().UTC()
	rec.state, rec.holder, rec.leaseStart = leaseReserved, holder, now
	rec.leaseEnd = time.Time{}
	if duration > 0 {
		rec.leaseEnd = now.Add(duration)
	}
	s.auditLocked(id, "reserve", holder)
	return s.resultLocked(rec), nil
}

// Deliver moves a reserved lease to delivered for the same holder.
func (s *accountSection) Deliver(id, holder string) (LeaseResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return LeaseResult{}, ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state != leaseReserved || rec.holder != holder {
		return LeaseResult{}, ErrInvalidTransition
	}
	rec.state = leaseDelivered
	rec.everLeased = true
	s.auditLocked(id, "deliver", holder)
	return s.resultLocked(rec), nil
}

// Renew extends a timed lease before expiry, same holder only.
func (s *accountSection) Renew(id, holder string, duration time.Duration) (LeaseResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return LeaseResult{}, ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state == leaseFree || rec.holder != holder {
		return LeaseResult{}, ErrLeaseNotHeld
	}
	if duration <= 0 {
		return LeaseResult{}, fmt.Errorf("%w: renew duration must be positive", ErrInvalidTransition)
	}
	rec.leaseEnd = s.now().UTC().Add(duration)
	s.auditLocked(id, "renew", holder)
	return s.resultLocked(rec), nil
}

// Release frees the lease (holder or internal operator) and cuts
// the previous holder: the next reserve needs sanitization proof.
func (s *accountSection) Release(id, holder string, operator bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state == leaseFree {
		return nil
	}
	if !operator && rec.holder != holder {
		return ErrLeaseNotHeld
	}
	prev := rec.holder
	rec.state, rec.holder, rec.sanitizedFor = leaseFree, "", ""
	rec.sanitizeActor, rec.sanitizeMethod, rec.sanitizeProof = "", "", ""
	rec.sanitizeActor, rec.sanitizeMethod, rec.sanitizeProof = "", "", ""
	rec.leaseStart, rec.leaseEnd = time.Time{}, time.Time{}
	s.auditLocked(id, "release", prev)
	return nil
}

// Cancel is release of a not-yet-delivered reservation by its holder.
func (s *accountSection) Cancel(id, holder string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state != leaseReserved || rec.holder != holder {
		return ErrInvalidTransition
	}
	rec.state, rec.holder = leaseFree, ""
	rec.leaseStart, rec.leaseEnd = time.Time{}, time.Time{}
	s.auditLocked(id, "cancel", holder)
	return nil
}

// MarkSanitized records that the session was sanitized for the next
// holder. Actor, method and proof reference are all mandatory and
// audited: without them there is no sanitization record and the
// handover stays refused. The method itself is owner decision 2;
// this core only refuses to record an unattributed claim.
func (s *accountSection) MarkSanitized(id, nextHolder, actor, method, proof string) error {
	if strings.TrimSpace(nextHolder) == "" || strings.TrimSpace(actor) == "" || strings.TrimSpace(method) == "" || strings.TrimSpace(proof) == "" {
		return fmt.Errorf("%w: sanitize requires next holder, actor, method and proof", ErrSanitizationProof)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return ErrAccountNotFound
	}
	s.expireLocked(rec)
	if rec.state != leaseFree {
		return ErrLeaseHeld
	}
	rec.sanitizedFor = nextHolder
	rec.sanitizeActor, rec.sanitizeMethod, rec.sanitizeProof = actor, method, proof
	s.audit = append(s.audit, auditEntry{
		At: s.now().UTC(), AccountID: id, Action: "sanitize", Holder: nextHolder,
		Actor: actor, Method: method, Proof: proof,
	})
	return nil
}

// Status returns the authorized result only.
func (s *accountSection) Status(id string) (LeaseResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.accounts[id]
	if !ok {
		return LeaseResult{}, ErrAccountNotFound
	}
	s.expireLocked(rec)
	return s.resultLocked(rec), nil
}

func (s *accountSection) resultLocked(rec *accountRecord) LeaseResult {
	return LeaseResult{AccountID: rec.id, Holder: rec.holder, State: string(rec.state),
		Start: rec.leaseStart, End: rec.leaseEnd}
}

// Audit returns a copy of the append-only audit trail.
func (s *accountSection) Audit() []auditEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]auditEntry(nil), s.audit...)
}

// SweepExpired auto-releases every timed lease past its end.
func (s *accountSection) SweepExpired() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, rec := range s.accounts {
		before := rec.state
		s.expireLocked(rec)
		if before != leaseFree && rec.state == leaseFree {
			n++
		}
	}
	return n
}
