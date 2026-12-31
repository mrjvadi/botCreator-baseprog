package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
)

type stubService struct{ endpoints []core.Endpoint }

func (s stubService) Name() string               { return "stub" }
func (s stubService) Version() string            { return "v1" }
func (s stubService) Endpoints() []core.Endpoint { return s.endpoints }
func (s stubService) Agents() []core.Agent       { return nil }

func stubEndpointHandler(ctx context.Context, req []byte) ([]byte, error) { return []byte(`{}`), nil }

// An endpoint marked Internal must get no HTTP route at all — not a 401,
// not a 403, simply nothing an API-key holder can reach. These endpoints
// necessarily expose raw provider keys (which name the upstream a price
// came from), so the guarantee is that the public gateway cannot serve
// them under any credential.
func TestInternalEndpointsGetNoHTTPRoute(t *testing.T) {
	t.Setenv("API_KEYS", "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e:pro")

	reg := core.NewRegistry()
	reg.Register(stubService{endpoints: []core.Endpoint{
		{Name: "public-thing", Handler: stubEndpointHandler},
		{Name: "secret-thing", Handler: stubEndpointHandler, Internal: true},
	}})

	rdb := newTestRedis(t)
	srv := New(":0", reg, Deps{
		Keys:  apikeys.NewStore(rdb, map[string]string{"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e": "pro"}),
		Redis: rdb,
	})

	for path, wantPublic := range map[string]bool{
		"/v1/stub/public-thing": true,
		"/v1/stub/secret-thing": false,
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-API-Key", "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e")
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)

		if wantPublic && rec.Code == http.StatusNotFound {
			t.Errorf("%s: public endpoint is not routed (404)", path)
		}
		if !wantPublic && rec.Code != http.StatusNotFound {
			t.Errorf("%s: internal endpoint is reachable over HTTP (status %d) — it must have no route at all", path, rec.Code)
		}
	}
}
