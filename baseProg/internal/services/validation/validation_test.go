package validation

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

func testService(t *testing.T) *Service {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	cfg := platformconfig.ValidationConfig{
		DailyUnitCap: 100, MXLookupEnabled: true, MXTimeout: time.Second,
		CacheTTL: time.Minute, AppealRetentionDays: 90,
		VPNNetworks: []string{"203.0.113.0/24"},
	}
	cfg.Enabled = true
	var db *mongo.Database
	if url := os.Getenv("MONGO_TEST_URL"); url != "" {
		client, err := mongo.Connect(options.Client().ApplyURI(url))
		if err == nil {
			db = client.Database("validation_test")
			t.Cleanup(func() { _ = db.Drop(context.Background()) })
		}
	}
	return New(Config{
		ValidationConfig: cfg,
		Redis:            redis.NewClient(&redis.Options{Addr: mr.Addr()}),
		Mongo:            db,
		LookupMX: func(ctx context.Context, domain string) ([]*net.MX, error) {
			if domain == "nomx.example" {
				return nil, nil
			}
			return []*net.MX{{Host: "mx." + domain, Pref: 10}}, nil
		},
	})
}

func callerCtx() context.Context {
	return core.WithCaller(context.Background(), core.Caller{Owner: "proj", KeyID: "abc123"})
}

func TestRiskScoring(t *testing.T) {
	svc := testService(t)
	out, err := svc.risk(callerCtx(), []byte(`{"email":"user@example.com","phone":"09123456789","ip":"198.51.100.7"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp riskResponse
	if json.Unmarshal(out, &resp) != nil || resp.Decision != "allow" || resp.SingleSignalBlock {
		t.Fatalf("clean risk = %s", out)
	}
	// Disposable + role + VPN network: challenge, with reasons, and
	// still never a single-signal block.
	out, err = svc.risk(callerCtx(), []byte(`{"email":"admin@mailinator.com","ip":"203.0.113.9"}`))
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(out, &resp) != nil || resp.Decision != "challenge" || len(resp.Signals) < 3 {
		t.Fatalf("risky = %s", out)
	}
	// Cached second call is labeled and identical in score.
	out2, err := svc.risk(callerCtx(), []byte(`{"email":"admin@mailinator.com","ip":"203.0.113.9"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp2 riskResponse
	if json.Unmarshal(out2, &resp2) != nil || !resp2.Cached || resp2.Score != resp.Score {
		t.Fatalf("cached = %s", out2)
	}
	// Invalid shapes score, missing MX scores, empty request rejected.
	out, err = svc.risk(callerCtx(), []byte(`{"email":"not-an-email"}`))
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(out, &resp) != nil || resp.Score == 0 {
		t.Fatalf("invalid email scored 0: %s", out)
	}
	if _, err := svc.risk(callerCtx(), []byte(`{}`)); err == nil {
		t.Fatal("empty risk request accepted")
	}
	if _, err := svc.risk(context.Background(), []byte(`{"email":"a@example.com"}`)); err == nil {
		t.Fatal("identity-less risk accepted")
	}
}

func TestAppealFlow(t *testing.T) {
	svc := testService(t)
	if svc.appeals == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	out, err := svc.appeal(callerCtx(), []byte(`{"reason":"real user blocked by mistake"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if json.Unmarshal(out, &resp) != nil || resp["appeal_id"] == "" || resp["status"] != "received" {
		t.Fatalf("appeal = %s", out)
	}
	id := resp["appeal_id"].(string)
	out, err = svc.appealStatus(callerCtx(), []byte(`{"appeal_id":"`+id+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	// Another credential instance cannot read the appeal.
	other := core.WithCaller(context.Background(), core.Caller{Owner: "other", KeyID: "zzz"})
	if _, err := svc.appealStatus(other, []byte(`{"appeal_id":"`+id+`"}`)); err == nil {
		t.Fatal("cross-owner appeal read accepted")
	}
}
