package busid

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// Real-NATS negative test (LAW-BASEPROG-INTERNAL-12): the generated
// server ACL is enforced by an actual nats-server, not just by the
// in-process edge check. Set NATS_SERVER_BIN to the nats-server
// binary; the wave-0 gate run does, and a skip here is never
// counted as green there.
func TestRealNATSACLNegative(t *testing.T) {
	bin := os.Getenv("NATS_SERVER_BIN")
	if bin == "" {
		t.Skip("NATS_SERVER_BIN unset: real nats-server not available in this environment")
	}
	signers := map[string]*Signer{}
	reg := &Registry{Keys: map[string]string{}}
	for _, id := range Identities {
		signers[id] = testSigner(t, id)
		reg.Keys[id] = signers[id].PublicKey()
	}
	authBlock, err := ServerConfig(reg)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	dir := t.TempDir()
	conf := filepath.Join(dir, "nats.conf")
	body := fmt.Sprintf("listen: 127.0.0.1:%d\n%s", port, authBlock)
	if err := os.WriteFile(conf, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-c", conf)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	url := fmt.Sprintf("nats://127.0.0.1:%d", port)

	connect := func(id string) *nats.Conn {
		t.Helper()
		opts, err := ConnectOptions(id, signers[id], url, "", true)
		if err != nil {
			t.Fatal(err)
		}
		opts = append(opts, nats.Timeout(2*time.Second), nats.NoReconnect())
		var nc *nats.Conn
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			nc, err = nats.Connect(url, opts...)
			if err == nil {
				return nc
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("connect as %s: %v", id, err)
		return nil
	}

	// Anonymous client is refused by the server.
	if nc, err := nats.Connect(url, nats.Timeout(2*time.Second), nats.NoReconnect()); err == nil {
		nc.Close()
		t.Fatal("anonymous client connected to authenticated bus")
	}
	// Wrong credential (valid seed, unregistered key) is refused.
	stranger := testSigner(t, "news")
	opts, _ := ConnectOptions("news", stranger, url, "", true)
	if nc, err := nats.Connect(url, append(opts, nats.Timeout(2*time.Second), nats.NoReconnect())...); err == nil {
		nc.Close()
		t.Fatal("unregistered credential connected")
	}

	chart := connect("chart")
	defer chart.Close()
	received := make(chan *nats.Msg, 4)
	if _, err := chart.Subscribe("currency.symbol.price_changed.v1", func(m *nats.Msg) { received <- m }); err != nil {
		t.Fatal(err)
	}
	platform := connect(Platform)
	defer platform.Close()
	adminReceived := make(chan *nats.Msg, 4)
	if _, err := platform.Subscribe("admin.trigger", func(m *nats.Msg) { adminReceived <- m }); err != nil {
		t.Fatal(err)
	}
	chart.Flush()
	platform.Flush()

	// Another service's credential cannot publish currency's event
	// or an admin command: server ACL drops it, nothing arrives.
	news := connect("news")
	defer news.Close()
	forged := &nats.Msg{Subject: "currency.symbol.price_changed.v1", Data: []byte(`{"symbol":"usd"}`), Header: nats.Header{}}
	if err := signers["news"].Sign(forged, forged.Subject, Claims{}, time.Minute); err != nil {
		t.Fatal(err)
	}
	news.PublishMsg(forged)
	news.Publish("admin.trigger", []byte(`{"service":"currency","agent":"tgju-fetcher"}`))
	// Consumer credential cannot publish admin or subscribe internal.
	consumer := connect(CreatorBot)
	defer consumer.Close()
	consumer.Publish("admin.trigger", []byte(`{"service":"currency","agent":"tgju-fetcher"}`))
	if _, err := consumer.Subscribe("internal.currency.raw.updated", func(m *nats.Msg) { received <- m }); err != nil {
		t.Logf("consumer internal subscribe error (acceptable): %v", err)
	}
	news.Flush()
	consumer.Flush()
	select {
	case m := <-received:
		t.Fatalf("forged/out-of-ACL event delivered: %s %s", m.Subject, m.Data)
	case m := <-adminReceived:
		t.Fatalf("out-of-ACL admin command delivered: %s", m.Data)
	case <-time.After(700 * time.Millisecond):
	}

	// The legitimate publisher's signed event arrives and verifies.
	currency := connect("currency")
	defer currency.Close()
	event := &nats.Msg{Subject: "currency.symbol.price_changed.v1", Data: []byte(`{"symbol":"usd"}`), Header: nats.Header{}}
	if err := signers["currency"].Sign(event, event.Subject, Claims{}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := currency.PublishMsg(event); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-received:
		claims, err := NewVerifier(reg).Verify(m, m.Subject)
		if err != nil || claims.Identity != "currency" {
			t.Fatalf("legitimate event failed verification: %+v %v", claims, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("legitimate currency event not delivered")
	}

	// The panel identity can publish the admin command it owns.
	panel := connect(AdminPanel)
	defer panel.Close()
	cmdMsg := &nats.Msg{Subject: "admin.trigger", Data: []byte(`{"service":"currency","agent":"tgju-fetcher"}`), Header: nats.Header{}}
	if err := signers[AdminPanel].Sign(cmdMsg, cmdMsg.Subject, Claims{Operator: "op-1", Role: "admin", Scope: "admin.trigger"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := panel.PublishMsg(cmdMsg); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-adminReceived:
		claims, err := NewVerifier(reg).Verify(m, m.Subject)
		if err != nil || claims.Identity != AdminPanel || claims.Operator != "op-1" {
			t.Fatalf("panel admin command failed verification: %+v %v", claims, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("panel admin command not delivered")
	}
}
