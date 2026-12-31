package telegram

import (
	"errors"
	"testing"
	"time"
)

// Negative lease duration is rejected, never an endless lease.
func TestRound2NegativeLeaseDurationRejected(t *testing.T) {
	s := newAccountSection(nil)
	if err := s.RegisterTestAccount("acc-1", []byte("fake-session")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve("acc-1", "proj-a", -time.Hour); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("negative duration err = %v, want invalid transition", err)
	}
	st, err := s.Status("acc-1")
	if err != nil || st.State != "free" || st.Holder != "" {
		t.Fatalf("account leased by negative duration: %+v %v", st, err)
	}
	// Zero (exclusive until release) and positive still work.
	if _, err := s.Reserve("acc-1", "proj-a", 0); err != nil {
		t.Fatalf("zero duration reserve: %v", err)
	}
}

// MarkSanitized requires actor, method and proof, and audits them.
func TestRound2MarkSanitizedRequiresEvidence(t *testing.T) {
	s := newAccountSection(nil)
	if err := s.RegisterTestAccount("acc-1", []byte("fake-session")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve("acc-1", "proj-a", time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Deliver("acc-1", "proj-a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Release("acc-1", "proj-a", false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][4]string{
		{"", "op", "method", "proof"},
		{"proj-b", "", "method", "proof"},
		{"proj-b", "op", "", "proof"},
		{"proj-b", "op", "method", ""},
	} {
		if err := s.MarkSanitized("acc-1", tc[0], tc[1], tc[2], tc[3]); !errors.Is(err, ErrSanitizationProof) {
			t.Fatalf("MarkSanitized%v err = %v, want proof required", tc, err)
		}
	}
	// Handover still refused after the unattributed attempts.
	if _, err := s.Reserve("acc-1", "proj-b", time.Hour); !errors.Is(err, ErrSanitizationProof) {
		t.Fatalf("handover without evidence err = %v", err)
	}
	if err := s.MarkSanitized("acc-1", "proj-b", "operator-1", "test-method", "proof-ref-1"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range s.Audit() {
		if e.Action == "sanitize" {
			found = true
			if e.Actor != "operator-1" || e.Method != "test-method" || e.Proof != "proof-ref-1" || e.Holder != "proj-b" {
				t.Fatalf("sanitize audit incomplete: %+v", e)
			}
		}
	}
	if !found {
		t.Fatal("sanitize audit entry missing")
	}
	if _, err := s.Reserve("acc-1", "proj-b", time.Hour); err != nil {
		t.Fatalf("handover after evidenced sanitization: %v", err)
	}
}
