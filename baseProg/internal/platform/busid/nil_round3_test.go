package busid

import (
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// Round 3: the signed envelope carries the instance; tampering with
// the instance header breaks the signature, and the verified claims
// expose exactly the signed instance.
func TestNilRound3EnvelopeInstanceSigned(t *testing.T) {
	if err := RegisterConsumerProject("proj-env",
		[]string{"nil.chat"}, []string{"inst-1", "inst-2"}); err != nil {
		t.Fatal(err)
	}
	identity := ConsumerIdentity("proj-env", "inst-1")
	signer := testSigner(t, identity)
	verifier := NewVerifier(testRegistry(signer))
	msg := &nats.Msg{Subject: "svc.v1.nil.chat", Data: []byte(`{"request_id":"r","text":"hi"}`), Header: nats.Header{}}
	if err := signer.Sign(msg, "svc.v1.nil.chat",
		Claims{Scope: "nil.chat", Instance: "inst-1"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	claims, err := verifier.Verify(msg, "svc.v1.nil.chat")
	if err != nil || claims.Instance != "inst-1" || claims.Identity != identity {
		t.Fatalf("instance envelope verify: %+v %v", claims, err)
	}
	// Tampered instance header must fail signature verification.
	msg2 := &nats.Msg{Subject: "svc.v1.nil.chat", Data: []byte(`{"request_id":"r","text":"hi"}`), Header: nats.Header{}}
	if err := signer.Sign(msg2, "svc.v1.nil.chat",
		Claims{Scope: "nil.chat", Instance: "inst-1"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	msg2.Header.Set(HeaderInstance, "inst-2")
	if _, err := NewVerifier(testRegistry(signer)).Verify(msg2, "svc.v1.nil.chat"); err == nil {
		t.Fatal("tampered instance header accepted")
	}
	// Body instance claim is an identity claim and is rejected.
	if err := RejectBodyIdentity([]byte(`{"instance_id":"inst-2","text":"hi"}`)); err == nil {
		t.Fatal("body instance_id must be rejected")
	}
}
