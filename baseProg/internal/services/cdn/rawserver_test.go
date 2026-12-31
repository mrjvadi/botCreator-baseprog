package cdn

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func testRawMux(t *testing.T) (http.Handler, string) {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	const key = "test-key"
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	srv := NewRawServer("", store, 10<<20, rdb, map[string]string{key: "pro"})
	return srv.httpServer.Handler, key
}

func uploadRequest(t *testing.T, filename, content string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	part.Write([]byte(content))
	w.Close()
	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestRawUploadRequiresAPIKey(t *testing.T) {
	mux, _ := testRawMux(t)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, uploadRequest(t, "a.txt", "hello"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 without an API key", rec.Code)
	}
}

func TestRawUploadThenServe(t *testing.T) {
	mux, key := testRawMux(t)

	req := uploadRequest(t, "photo.jpg", "raw bytes for a test")
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var up uploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	if up.ID == "" || up.Filename != "photo.jpg" {
		t.Fatalf("unexpected upload response: %+v", up)
	}
	if !strings.Contains(up.URL, up.ID) {
		t.Fatalf("URL %q should contain the id %q", up.URL, up.ID)
	}

	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/f/"+up.ID+"/photo.jpg", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("serve status = %d", getRec.Code)
	}
	if getRec.Body.String() != "raw bytes for a test" {
		t.Fatalf("served content = %q", getRec.Body.String())
	}
	if cc := getRec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("Cache-Control = %q, want immutable", cc)
	}
}

func TestRawServeUnknownIDIs404(t *testing.T) {
	mux, _ := testRawMux(t)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/f/deadbeefdeadbeefdeadbeefdeadbeef/x.jpg", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestRawUploadEmptyFileIsRejected(t *testing.T) {
	mux, key := testRawMux(t)
	req := uploadRequest(t, "empty.txt", "")
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an empty file", rec.Code)
	}
}

func TestRawHealthNeedsNoAPIKey(t *testing.T) {
	mux, _ := testRawMux(t)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

// A2-P1-02 round 2: the cdn upload brake trips on repeated wrong
// keys, and a valid key from the same source is not locked out by
// failures against a different key.
func TestRawUploadAuthBrake(t *testing.T) {
	mux, key := testRawMux(t)
	var code int
	for i := 0; i < 12; i++ {
		req := uploadRequest(t, "a.txt", "hello")
		req.Header.Set("X-API-Key", "wrong-key")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		code = rec.Code
	}
	if code != http.StatusTooManyRequests {
		t.Fatalf("after repeated wrong keys status=%d, want 429", code)
	}
	req := uploadRequest(t, "a.txt", "hello")
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid key locked out by other key failures: status=%d body=%s", rec.Code, rec.Body.String())
	}
}
