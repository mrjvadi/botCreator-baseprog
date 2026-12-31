// Command admin is baseProg's standalone operations panel. It is its own
// Go module, in its own repo, deliberately independent of baseProg's
// module — see internal/admin's package doc: this binary talks to the
// rest of the platform only over NATS, never a Go import of anything
// baseProg-specific.
package main

import (
	"bufio"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"

	"baseprog-admin/internal/admin"
)

func main() {
	loadDotEnv(".env")

	natsURL := getenv("NATS_URL", nats.DefaultURL)
	addr := getenv("ADMIN_ADDR", "127.0.0.1:8091")

	// LAW-BASEPROG-AUTH-08 + required configuration: a sample/weak/missing
	// operator key aborts startup instead of serving a
	// panel whose operations are guaranteed to fail closed.
	keys, err := admin.LoadKeyStore()
	if err != nil {
		log.Fatalf("admin: %v", err)
	}
	// The shared admin/internal tokens are removed
	// (LAW-BASEPROG-INTERNAL-12): the panel connects only as the
	// admin-panel bus identity over TLS.
	for _, name := range []string{"BASEPROG_ADMIN_TOKEN", "BASEPROG_INTERNAL_TOKEN"} {
		if os.Getenv(name) != "" {
			log.Fatalf("admin: %s is removed; use BASEPROG_BUS_IDENTITY_DIR", name)
		}
	}
	bus, err := admin.LoadBusIdentity(os.Getenv("BASEPROG_BUS_IDENTITY_DIR"), os.Getenv("BASEPROG_BUS_REGISTRY_FILE"))
	if err != nil {
		log.Fatalf("admin: %v", err)
	}
	opts, err := bus.ConnectOptions(natsURL, os.Getenv("BASEPROG_BUS_TLS_CA_FILE"),
		os.Getenv("BASEPROG_BUS_ALLOW_PLAINTEXT_LOOPBACK") == "1")
	if err != nil {
		log.Fatalf("admin: %v", err)
	}
	nc, err := nats.Connect(natsURL, opts...)
	if err != nil {
		log.Fatalf("admin: nats connect failed: %v", err)
	}
	defer nc.Drain()

	hub := admin.NewHub(bus)
	if err := hub.Subscribe(nc); err != nil {
		log.Fatalf("admin: subscribe to event subjects: %v", err)
	}

	client := &admin.Client{NC: nc, Bus: bus}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	history := admin.NewHistory()
	go history.Run(ctx, client, 30*time.Second)

	mux := admin.NewMux(client, hub, history, admin.NewAuth(keys))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20}

	go func() {
		log.Printf("admin: listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("admin: http: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("admin: shutting down...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(shutCtx)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv is a small, deliberate duplicate of internal/platform/config's
// loadDotEnv — this binary must not import that package (see the package
// doc above), so it carries its own copy of the same simple KEY=VALUE
// parser instead. Missing file is not an error; a variable already set in
// the real environment is never overwritten.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
