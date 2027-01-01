package news

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWave2RobotsErrorNegativeCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	client := fixtureSafeClient(t, srv, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	ex := newExtractor(client, "test-agent", 0)
	u := "http://public.test/article"
	for i := 0; i < 3; i++ {
		if ex.allowedByRobotsURL(context.Background(), u) {
			t.Fatal("robots 500 must deny")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("robots fetched %d times, want 1 (negative cache)", hits.Load())
	}
}

func TestWave2DegradedWithoutMongo(t *testing.T) {
	svc := New(Config{})
	if svc.Agents() != nil {
		t.Fatal("degraded news must have no agents")
	}
	for _, ep := range svc.Endpoints() {
		if _, err := ep.Handler(context.Background(), []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "unavailable") {
			t.Fatalf("endpoint %s degraded error = %v", ep.Name, err)
		}
	}
}
