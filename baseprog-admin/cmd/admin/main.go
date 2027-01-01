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
	"fmt"
	"log"
	"net"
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
	// Container healthcheck (distroless has no shell or wget):
	// `admin -healthcheck` probes the local /healthz and exits
	// 0 only when the bus is connected (ADMIN-20).
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		addr := getenv("ADMIN_ADDR", "127.0.0.1:8091")
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			os.Exit(1)
		}
		if host == "" {
			host = "127.0.0.1"
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
		if err != nil {
			os.Exit(1)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}
	if err := loadDotEnv(".env"); err != nil {
		log.Fatalf("admin: %v", err)
	}

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		log.Fatalf("admin: NATS_URL is required (tls:// bus URL)")
	}
	addr := getenv("ADMIN_ADDR", "127.0.0.1:8091")
	if err := validateListenAddr(addr, os.Getenv("ADMIN_ALLOW_NON_LOOPBACK") == "1"); err != nil {
		log.Fatalf("admin: %v", err)
	}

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
	// Header, body-read and write time are all bounded (round 2);
	// SSE is the one long-lived response and it ends with the
	// request context, so WriteTimeout is not set globally: it
	// would kill the event stream. Body reads are bounded by
	// ReadTimeout plus the per-route MaxBytesReader caps.
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 20}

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

// validateListenAddr keeps the panel on loopback by default
// (ADMIN-19/21, round 2): any non-loopback bind, including a bare
// :port which binds every interface, needs the explicit
// ADMIN_ALLOW_NON_LOOPBACK=1 opt-in (compose sets it explicitly
// and publishes the host port on loopback only; a bare bind
// behind a TLS reverse proxy is the other sanctioned shape).
func validateListenAddr(addr string, allowNonLoopback bool) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return fmt.Errorf("ADMIN_ADDR %q is not host:port", addr)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	if !allowNonLoopback {
		return fmt.Errorf("ADMIN_ADDR %q is not loopback; set ADMIN_ALLOW_NON_LOOPBACK=1 only behind a TLS reverse proxy", addr)
	}
	return nil
}

// loadDotEnv is a strict KEY=VALUE parser (F2-P2-06): a malformed
// line, export prefix, unmatched quote, duplicate key or overlong
// line aborts startup naming the variable, never printing a value.
// Missing file is not an error; a variable already set in the real
// environment is never overwritten.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()
	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			return fmt.Errorf(".env line %d: export prefix is not supported", lineNo)
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf(".env line %d: expected KEY=VALUE", lineNo)
		}
		k = strings.TrimSpace(k)
		if k == "" || strings.ContainsAny(k, " \t") {
			return fmt.Errorf(".env line %d: invalid variable name", lineNo)
		}
		if seen[k] {
			return fmt.Errorf(".env: duplicate variable %s", k)
		}
		seen[k] = true
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
			if v[len(v)-1] != v[0] {
				return fmt.Errorf(".env: unmatched quote for %s", k)
			}
			v = v[1 : len(v)-1]
		} else if strings.ContainsAny(v, `"'`) {
			return fmt.Errorf(".env: unmatched quote for %s", k)
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	return scanner.Err()
}
