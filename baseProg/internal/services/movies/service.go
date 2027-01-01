package movies

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/providerhttp"
	"baseprog/internal/platform/svcx"
)

type Config struct {
	platformconfig.MoviesConfig
	Redis   *redis.Client
	Mongo   *mongo.Database
	Publish Publisher
}
type Service struct {
	store *Store
	agent *tmdbAgent
	cache *redis.Client
}

const cacheTTL = 10 * time.Second

type flexInt = svcx.FlexInt

type flexInt64 int64

func (n *flexInt64) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = 0
		return nil
	}
	s := strings.Trim(string(b), `"`)
	if s == "" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*n = flexInt64(v)
	return nil
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Printf("movies: mongo unavailable; endpoints return unavailable and ingestion is disabled")
		return &Service{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := NewStore(ctx, cfg.Mongo)
	if err != nil {
		log.Printf("movies: store init failed (%v); endpoints return unavailable and ingestion is disabled", err)
		return &Service{}
	}
	service := &Service{store: store, cache: cfg.Redis}
	token := envLookup(cfg.TMDBTokenEnv)
	if token == "" || !containsSource(cfg.EnabledSources, "tmdb") {
		log.Printf("movies: TMDB ingestion disabled; local read/search endpoints remain available")
		return service
	}
	provider := &tmdbClient{baseURL: cfg.TMDB.BaseURL, token: token, region: cfg.Region, language: cfg.Language, http: providerhttp.Client(&http.Client{Timeout: cfg.Timeout}), pageLimit: cfg.PageLimit, retryBase: cfg.Retry.BaseDelay}
	service.agent = &tmdbAgent{provider: provider, store: store, interval: cfg.FetchInterval, timeout: cfg.CycleTimeout, overlap: cfg.ChangeOverlap, publish: cfg.Publish, box: outbox.New(cfg.Mongo, "movies", cfg.Publish)}
	// Outbox indexes are created in the wiring (NEWS-16 round-2
	// amendment): relay, pending-payload unique and sent TTL.
	if service.agent.box != nil {
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := service.agent.box.EnsureIndexes(ictx); err != nil {
			log.Printf("movies: DEGRADED outbox indexes: %v", err)
		}
		icancel()
	}
	return service
}

func envLookup(name string) string {
	if name == "" {
		return ""
	}
	return os.Getenv(name)
}

func containsSource(sources []string, want string) bool {
	for _, item := range sources {
		if strings.EqualFold(strings.TrimSpace(item), want) {
			return true
		}
	}
	return false
}

func (s *Service) Name() string    { return "movies" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	if s.agent == nil {
		return nil
	}
	return []core.Agent{s.agent}
}
func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{{Name: "latest", Handler: s.latest}, {Name: "upcoming", Handler: s.upcoming}, {Name: "trending", Handler: s.trending}, {Name: "item", Handler: s.item}, {Name: "search", Handler: s.search}, {Name: "changes", Handler: s.changes}}
}

type listRequest struct {
	Query    string  `json:"q"`
	Language string  `json:"language"`
	Region   string  `json:"region"`
	Genre    string  `json:"genre"`
	Person   string  `json:"person"`
	Year     string  `json:"year"`
	Limit    flexInt `json:"limit"`
	Skip     flexInt `json:"skip"`
}

func (r listRequest) filter(mode string) Filter {
	return Filter{Query: strings.TrimSpace(r.Query), Language: strings.TrimSpace(r.Language), Region: strings.ToUpper(strings.TrimSpace(r.Region)), Genre: strings.TrimSpace(r.Genre), Person: strings.TrimSpace(r.Person), Year: strings.TrimSpace(r.Year), Mode: mode, Limit: int(r.Limit), Skip: int(r.Skip)}
}
func parseList(req []byte) (listRequest, error) {
	var body listRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return body, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit < 0 || body.Skip < 0 || body.Skip > 10000 {
		return body, fmt.Errorf("%w: limit and skip out of range", core.ErrBadRequest)
	}
	for _, v := range []string{body.Query, body.Language, body.Region, body.Genre, body.Person} {
		if len(v) > 200 {
			return body, fmt.Errorf("%w: filter too long", core.ErrBadRequest)
		}
	}
	if body.Limit > 200 {
		body.Limit = 200
	}
	if body.Year != "" {
		if len(body.Year) != 4 || body.Year[0] < '0' || body.Year[0] > '9' {
			return body, fmt.Errorf("%w: year must contain four digits", core.ErrBadRequest)
		}
		if _, err := strconv.Atoi(body.Year); err != nil {
			return body, fmt.Errorf("%w: invalid year", core.ErrBadRequest)
		}
	}
	return body, nil
}
func listCacheKey(endpoint string, f Filter) string {
	v := url.Values{}
	v.Set("q", f.Query)
	v.Set("language", f.Language)
	v.Set("region", f.Region)
	v.Set("genre", f.Genre)
	v.Set("person", f.Person)
	v.Set("year", f.Year)
	v.Set("limit", strconv.Itoa(f.Limit))
	v.Set("skip", strconv.Itoa(f.Skip))
	return "movies:" + endpoint + ":" + v.Encode()
}
func (s *Service) list(ctx context.Context, req []byte, mode, endpoint string) ([]byte, error) {
	body, err := parseList(req)
	if err != nil {
		return nil, err
	}
	f := body.filter(mode)
	key := listCacheKey(endpoint, f)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}
	if s.store == nil {
		return nil, fmt.Errorf("movies store unavailable")
	}
	items, err := s.store.Query(ctx, f)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []MovieSummary{}
	}
	out, err := json.Marshal(map[string]any{"count": len(items), "movies": items})
	if err == nil && s.cache != nil {
		if err := s.cache.Set(ctx, key, out, cacheTTL).Err(); err != nil {
			log.Printf("movies: cache set failed: %v", err)
		}
	}
	return out, err
}
func (s *Service) latest(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "latest", "latest")
}
func (s *Service) upcoming(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "upcoming", "upcoming")
}
func (s *Service) trending(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "trending", "trending")
}
func (s *Service) search(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "", "search")
}

func (s *Service) item(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("movies store unavailable")
	}
	var body struct {
		ID flexInt64 `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid id", core.ErrBadRequest)
		}
	}
	if body.ID <= 0 {
		return nil, fmt.Errorf("%w: missing or invalid id", core.ErrBadRequest)
	}
	movie, ok, err := s.store.Get(ctx, int64(body.ID))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown movie %d", core.ErrNotFound, body.ID)
	}
	return json.Marshal(movie)
}
func (s *Service) changes(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("movies store unavailable")
	}
	var body struct{ Limit, Skip flexInt }
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit < 0 || body.Skip < 0 || body.Skip > 10000 {
		return nil, fmt.Errorf("%w: invalid pagination", core.ErrBadRequest)
	}
	if body.Limit > 200 {
		body.Limit = 200
	}
	items, err := s.store.Changes(ctx, int(body.Limit), int(body.Skip))
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []ChangeRecord{}
	}
	return json.Marshal(map[string]any{"count": len(items), "changes": items})
}
