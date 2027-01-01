package music

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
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
	platformconfig.MusicConfig
	Redis   *redis.Client
	Mongo   *mongo.Database
	Publish Publisher
	// Voice is the central stt client on the music -> stt edge;
	// nil keeps voice-search explicitly unavailable.
	Voice VoiceTranscriber
}
type Service struct {
	store *Store
	agent *musicAgent
	cache *redis.Client
	voice VoiceTranscriber
}

const cacheTTL = 10 * time.Second

type flexInt = svcx.FlexInt

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Printf("music: mongo unavailable; endpoints return unavailable and ingestion is disabled")
		return &Service{voice: cfg.Voice}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := NewStore(ctx, cfg.Mongo)
	if err != nil {
		log.Printf("music: store init failed (%v); endpoints return unavailable and ingestion is disabled", err)
		return &Service{voice: cfg.Voice}
	}
	service := &Service{store: store, cache: cfg.Redis, voice: cfg.Voice}

	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" || provider == "none" {
		log.Printf("music: ingestion disabled (MUSIC_PROVIDER=%q); local read/search endpoints remain available", provider)
		return service
	}
	if provider != "musicbrainz" {
		log.Printf("music: unknown MUSIC_PROVIDER %q; ingestion disabled, local read/search endpoints remain available", provider)
		return service
	}

	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		log.Printf("music: MUSIC_USER_AGENT is required for MusicBrainz ingestion; ingestion disabled, local read/search remain available")
		return service
	}
	mb := &musicBrainzClient{
		baseURL:      cfg.MusicBrainz.BaseURL,
		userAgent:    userAgent,
		releaseScope: cfg.ReleaseScope,
		http:         providerhttp.Client(&http.Client{Timeout: cfg.Timeout}),
		maxPages:     cfg.MaxPages,
		minInterval:  time.Second, // MusicBrainz ToS: polite default is 1 req/s, not operator-tunable.
		retryBase:    250 * time.Millisecond,
		coverArt: &coverArtClient{
			baseURL:   cfg.CoverArtBaseURL,
			userAgent: userAgent,
			http:      providerhttp.Client(&http.Client{Timeout: cfg.Timeout}),
			retryBase: 250 * time.Millisecond,
		},
	}
	service.agent = &musicAgent{
		provider: mb,
		store:    store,
		interval: cfg.FetchInterval,
		timeout:  cfg.CycleTimeout,
		overlap:  cfg.DateOverlap,
		publish:  cfg.Publish, box: outbox.New(cfg.Mongo, "music", cfg.Publish),
	}
	// Outbox indexes are created in the wiring (NEWS-16 round-2
	// amendment): relay, pending-payload unique and sent TTL.
	if service.agent.box != nil {
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := service.agent.box.EnsureIndexes(ictx); err != nil {
			log.Printf("music: DEGRADED outbox indexes: %v", err)
		}
		icancel()
	}
	return service
}

func (s *Service) Name() string    { return "music" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	if s.agent == nil {
		return nil
	}
	return []core.Agent{s.agent}
}
func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "latest", Handler: s.latest},
		{Name: "release", Handler: s.release},
		{Name: "recording", Handler: s.recording},
		{Name: "artist", Handler: s.artist},
		{Name: "search", Handler: s.search},
		{Name: "changes", Handler: s.changes},
		{Name: "voice-search", Handler: s.voiceSearch},
	}
}

type listRequest struct {
	Query    string  `json:"q"`
	Title    string  `json:"title"`
	Album    string  `json:"album"`
	Artist   string  `json:"artist"`
	Label    string  `json:"label"`
	ISRC     string  `json:"isrc"`
	Country  string  `json:"country"`
	Language string  `json:"language"`
	From     string  `json:"from"`
	To       string  `json:"to"`
	Limit    flexInt `json:"limit"`
	Skip     flexInt `json:"skip"`
}

func (r listRequest) filter() Filter {
	query := strings.TrimSpace(r.Query)
	if query == "" {
		query = strings.TrimSpace(r.Title)
	}
	if query == "" {
		query = strings.TrimSpace(r.Album)
	}
	return Filter{
		Query:    query,
		Artist:   strings.TrimSpace(r.Artist),
		Label:    strings.TrimSpace(r.Label),
		ISRC:     strings.TrimSpace(r.ISRC),
		Country:  strings.ToUpper(strings.TrimSpace(r.Country)),
		Language: strings.ToLower(strings.TrimSpace(r.Language)),
		From:     strings.TrimSpace(r.From),
		To:       strings.TrimSpace(r.To),
		Limit:    int(r.Limit),
		Skip:     int(r.Skip),
	}
}

func isLetters(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return s != ""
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
	for _, v := range []string{body.Query, body.Title, body.Album, body.Artist, body.Label, body.ISRC, body.Language} {
		if len(v) > 200 {
			return body, fmt.Errorf("%w: filter too long", core.ErrBadRequest)
		}
	}
	if body.Limit > 200 {
		body.Limit = 200
	}
	if c := strings.TrimSpace(body.Country); c != "" && (len(c) != 2 || !isLetters(c)) {
		return body, fmt.Errorf("%w: country must be a 2-letter code", core.ErrBadRequest)
	}
	if body.From != "" && body.To != "" && normalizeDate(body.From) > normalizeDate(body.To) {
		return body, fmt.Errorf("%w: from must not be after to", core.ErrBadRequest)
	}
	for _, d := range []string{body.From, body.To} {
		if strings.TrimSpace(d) == "" {
			continue
		}
		if normalizeDate(d) == "" {
			return body, fmt.Errorf("%w: invalid date, expected YYYY-MM-DD/YYYY-MM/YYYY", core.ErrBadRequest)
		}
	}
	return body, nil
}

func listCacheKey(endpoint string, f Filter) string {
	v := url.Values{}
	v.Set("q", f.Query)
	v.Set("artist", f.Artist)
	v.Set("label", f.Label)
	v.Set("isrc", f.ISRC)
	v.Set("country", f.Country)
	v.Set("language", f.Language)
	v.Set("from", f.From)
	v.Set("to", f.To)
	v.Set("limit", strconv.Itoa(f.Limit))
	v.Set("skip", strconv.Itoa(f.Skip))
	return "music:" + endpoint + ":" + v.Encode()
}

func (s *Service) list(ctx context.Context, req []byte, endpoint string) ([]byte, error) {
	body, err := parseList(req)
	if err != nil {
		return nil, err
	}
	f := body.filter()
	f.Mode = endpoint
	key := listCacheKey(endpoint, f)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}
	if s.store == nil {
		return nil, fmt.Errorf("music store unavailable")
	}
	items, err := s.store.QueryReleases(ctx, f)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []ReleaseSummary{}
	}
	for i := range items {
		items[i].CoverArtURL = providerhttp.ValidURL(items[i].CoverArtURL, "coverartarchive.org", ".archive.org")
	}
	out, err := json.Marshal(map[string]any{"count": len(items), "releases": items})
	if err == nil && s.cache != nil {
		if err := s.cache.Set(ctx, key, out, cacheTTL).Err(); err != nil {
			log.Printf("music: cache set failed: %v", err)
		}
	}
	return out, err
}
func (s *Service) latest(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "latest")
}
func (s *Service) search(ctx context.Context, req []byte) ([]byte, error) {
	return s.list(ctx, req, "search")
}

type idRequest struct {
	ID string `json:"id"`
}

func parseMBID(req []byte) (string, error) {
	var body idRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return "", fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	id := strings.ToLower(strings.TrimSpace(body.ID))
	if id == "" {
		return "", fmt.Errorf("%w: missing id", core.ErrBadRequest)
	}
	if !mbidPattern.MatchString(id) {
		return "", fmt.Errorf("%w: invalid mbid", core.ErrBadRequest)
	}
	return id, nil
}

func (s *Service) release(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("music store unavailable")
	}
	id, err := parseMBID(req)
	if err != nil {
		return nil, err
	}
	item, ok, err := s.store.GetRelease(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown release %s", core.ErrNotFound, id)
	}
	item.CoverArtURL = providerhttp.ValidURL(item.CoverArtURL, "coverartarchive.org", ".archive.org")
	var trackIDs []string
	if item.TrackIDsJSON != "" {
		_ = json.Unmarshal([]byte(item.TrackIDsJSON), &trackIDs)
	}
	tracks, err := s.store.GetRecordingsByIDs(ctx, trackIDs)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"release": item, "tracks": tracks})
}
func (s *Service) recording(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("music store unavailable")
	}
	id, err := parseMBID(req)
	if err != nil {
		return nil, err
	}
	item, ok, err := s.store.GetRecording(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown recording %s", core.ErrNotFound, id)
	}
	return json.Marshal(item)
}
func (s *Service) artist(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("music store unavailable")
	}
	id, err := parseMBID(req)
	if err != nil {
		return nil, err
	}
	item, ok, err := s.store.GetArtist(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown artist %s", core.ErrNotFound, id)
	}
	return json.Marshal(item)
}
func (s *Service) changes(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("music store unavailable")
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
		items = []Change{}
	}
	return json.Marshal(map[string]any{"count": len(items), "changes": items})
}
