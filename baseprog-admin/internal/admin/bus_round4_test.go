package admin

import (
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// Round 4: the general panel path really uses signScoped for nil
// admin (scope nil.admin:<project> + instance in the signed
// envelope), an empty instance is never signed, and the plain
// general sign refuses nil admin subjects.
func TestRound4PanelNilAdminSignScoped(t *testing.T) {
	kp, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := kp.PublicKey()
	bus := &BusIdentity{kp: kp, registry: map[string]string{panelIdentity: pub},
		seen: map[string]time.Time{}}

	// Plain general sign refuses nil admin (would sign scope=subject,
	// instance empty).
	msg := &nats.Msg{Subject: "svc.v1.nil.admin.status", Data: []byte(`{}`), Header: nats.Header{}}
	if err := bus.sign(msg, "svc.v1.nil.admin.status", "op-1", "admin"); err == nil {
		t.Fatal("general sign must refuse nil admin subject")
	}
	// signScoped with empty instance is never signed.
	msg = &nats.Msg{Subject: "svc.v1.nil.admin.status", Data: []byte(`{}`), Header: nats.Header{}}
	if err := bus.signScoped(msg, "svc.v1.nil.admin.status", "op-1", "admin",
		"nil.admin:creatorbot", ""); err == nil {
		t.Fatal("empty instance must never be signed for nil admin")
	}
	if msg.Header.Get(headerSignature) != "" {
		t.Fatal("refused envelope must carry no signature")
	}
	// Valid scoped envelope: scope and instance inside the signature.
	msg = &nats.Msg{Subject: "svc.v1.nil.admin.runs", Data: []byte(`{}`), Header: nats.Header{}}
	if err := bus.signScoped(msg, "svc.v1.nil.admin.runs", "op-1", "admin",
		"nil.admin:creatorbot", "inst-1"); err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get(headerScope) != "nil.admin:creatorbot" ||
		msg.Header.Get(headerInstance) != "inst-1" {
		t.Fatalf("scoped envelope headers: scope=%q instance=%q",
			msg.Header.Get(headerScope), msg.Header.Get(headerInstance))
	}
	if sender, err := bus.verify(msg, "svc.v1.nil.admin.runs"); err != nil || sender != panelIdentity {
		t.Fatalf("scoped envelope must verify: %s %v", sender, err)
	}
	// Tampering with the instance breaks the signature.
	msg2 := &nats.Msg{Subject: "svc.v1.nil.admin.runs", Data: []byte(`{}`), Header: nats.Header{}}
	if err := bus.signScoped(msg2, "svc.v1.nil.admin.runs", "op-1", "admin",
		"nil.admin:creatorbot", "inst-1"); err != nil {
		t.Fatal(err)
	}
	msg2.Header.Set(headerInstance, "inst-2")
	if _, err := bus.verify(msg2, "svc.v1.nil.admin.runs"); err == nil {
		t.Fatal("tampered instance must break verification")
	}

	// NilAdmin validates before any signing/sending: empty project
	// or instance and unknown actions are refused (no NC needed).
	client := &Client{Bus: bus}
	for _, tc := range [][3]string{
		{"", "inst-1", "status"}, {"creatorbot", "", "status"},
		{"creatorbot", "inst-1", "drop_all"}, {"bad--proj", "inst-1", "status"},
		{"creatorbot", "bad--inst", "status"},
	} {
		if _, err := client.NilAdmin("op-1", "admin", tc[0], tc[1], tc[2], nil); err == nil {
			t.Fatalf("NilAdmin %v must be refused", tc)
		}
	}
	// Registry identity shape: separator collision forms rejected.
	if validRegistryIdentity("inspectalpha--beta--main") ||
		validRegistryIdentity("a---b") || !validRegistryIdentity("creatorbot--main") {
		t.Fatal("registry identity separator shape wrong")
	}
}
