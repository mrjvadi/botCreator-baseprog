package admin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// LAW-BASEPROG-INTERNAL-12 panel side: the signed delegation
// envelope verifies only from the registered identity, and a
// forged operator or tampered body is rejected. The canonical
// string must match baseProg's busid implementation.
func TestPanelBusEnvelopeForgery(t *testing.T) {
	dir := t.TempDir()
	writeIdentity := func(name string) nkeys.KeyPair {
		kp, err := nkeys.CreateUser()
		if err != nil {
			t.Fatal(err)
		}
		seed, err := kp.Seed()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".seed"), append(seed, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return kp
	}
	panelKP := writeIdentity(panelIdentity)
	keys := map[string]string{}
	panelPub, _ := panelKP.PublicKey()
	keys[panelIdentity] = panelPub
	for _, id := range knownIdentities {
		if id == panelIdentity {
			continue
		}
		kp, err := nkeys.CreateUser()
		if err != nil {
			t.Fatal(err)
		}
		pub, _ := kp.PublicKey()
		keys[id] = pub
	}
	registry, err := json.Marshal(map[string]any{"keys": keys})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), registry, 0o644); err != nil {
		t.Fatal(err)
	}
	bus, err := LoadBusIdentity(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	msg := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{"owner":"o"}`), Header: nats.Header{}}
	if err := bus.sign(msg, "admin.keys.create", "op-1", "admin"); err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get(headerScope) != "admin.keys.create" {
		t.Fatalf("delegation scope = %q, want subject", msg.Header.Get(headerScope))
	}
	if sender, err := bus.verify(msg, "admin.keys.create"); err != nil || sender != panelIdentity {
		t.Fatalf("valid envelope rejected: %s %v", sender, err)
	}
	if _, err := bus.verify(msg, "admin.keys.create"); err == nil {
		t.Fatal("replayed envelope accepted")
	}
	// Forged operator claim after signing.
	forged := &nats.Msg{Subject: "admin.keys.create", Data: []byte(`{}`), Header: nats.Header{}}
	if err := bus.sign(forged, "admin.keys.create", "op-1", "readonly"); err != nil {
		t.Fatal(err)
	}
	forged.Header.Set(headerOperator, "victim")
	forged.Header.Set(headerRole, "admin")
	if _, err := bus.verify(forged, "admin.keys.create"); err == nil {
		t.Fatal("forged operator/role accepted")
	}
	// Unsigned message.
	if _, err := bus.verify(&nats.Msg{Data: []byte(`{}`)}, "admin.keys.create"); err == nil {
		t.Fatal("unsigned message accepted")
	}
	// Plaintext bus outside loopback override is refused.
	if _, err := bus.ConnectOptions("nats://nats:4222", "", true); err == nil {
		t.Fatal("plaintext non-loopback accepted")
	}
	if _, err := bus.ConnectOptions("tls://nats:4222", "", false); err == nil {
		t.Fatal("tls without CA accepted")
	}
	if _, err := bus.ConnectOptions("tls://user:pass@nats:4222", "", false); err == nil {
		t.Fatal("bus URL with embedded credentials accepted")
	}
	_ = time.Now
	// Mounting a directory with another identity's seed fails closed.
	if err := os.WriteFile(filepath.Join(dir, "currency.seed"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBusIdentity(dir, ""); err == nil {
		t.Fatal("panel bundle with a service seed accepted")
	}
}
