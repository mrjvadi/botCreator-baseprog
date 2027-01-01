package jokes

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"baseprog/internal/core"
)

// random returns 1..count random jokes matching the optional filters:
// {"language":"en","category":"pun","safe":true,"count":3}. Language
// defaults to JOKES_DEFAULT_LANGUAGE when omitted, so an unqualified call
// gets a predictable language instead of a random mix; category and
// count are unrestricted (count capped at 10) when omitted.
func (s *Service) random(ctx context.Context, req []byte) ([]byte, error) {
	if err := s.unavailable(); err != nil {
		return nil, err
	}
	var body randomRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Count < 0 {
		return nil, fmt.Errorf("%w: count must not be negative", core.ErrBadRequest)
	}
	count := int(body.Count)
	if count == 0 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	language := strings.ToLower(strings.TrimSpace(body.Language))
	if language == "" {
		language = strings.ToLower(strings.TrimSpace(s.defaultLanguage))
	}
	if len(language) > 35 || len(body.Category) > 64 {
		return nil, fmt.Errorf("%w: filter too long", core.ErrBadRequest)
	}
	// Random is never cached: a cached random repeats the same joke for
	// every caller in the TTL window (E2-P2-04).
	f := Filter{Language: language, Category: strings.ToLower(strings.TrimSpace(body.Category)), Safe: s.resolveSafe(boolPtr(body.Safe)), Limit: count}

	jokes, err := s.store.Random(ctx, f, count)
	if err != nil {
		return nil, err
	}
	if jokes == nil {
		jokes = []Joke{}
	}
	return json.Marshal(map[string]any{"count": len(jokes), "jokes": jokes})
}

// item returns a single joke by content ID: {"id": "<sha256>"}. Even a
// directly-guessed or leaked ID for an unsafe joke 404s when unsafe
// access isn't allowed — the safety gate applies here too, not just to
// random/search, so there's no bypass via a known ID.
func (s *Service) item(ctx context.Context, req []byte) ([]byte, error) {
	if err := s.unavailable(); err != nil {
		return nil, err
	}
	var body struct {
		ID   string    `json:"id"`
		Safe *flexBool `json:"safe"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.ID == "" || len(body.ID) > 128 {
		return nil, fmt.Errorf("%w: missing or invalid \"id\"", core.ErrBadRequest)
	}
	j, ok, err := s.store.Get(ctx, body.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	if !j.Safe && s.resolveSafe(boolPtr(body.Safe)) != nil {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	return json.Marshal(j)
}

// search queries only the local MongoDB catalog, filtered by q/language/
// category/safe with limit/skip pagination (limit capped at 200). Unlike
// random, language is unrestricted by default — an explicit search
// implies the caller already knows what they're looking for.
func (s *Service) search(ctx context.Context, req []byte) ([]byte, error) {
	if err := s.unavailable(); err != nil {
		return nil, err
	}
	var body searchRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit < 0 || body.Skip < 0 || body.Skip > 9800 {
		return nil, fmt.Errorf("%w: limit and skip out of range", core.ErrBadRequest)
	}
	if len(body.Query) > 200 || len(body.Language) > 35 || len(body.Category) > 64 {
		return nil, fmt.Errorf("%w: filter too long", core.ErrBadRequest)
	}
	limit := int(body.Limit)
	if limit > 200 {
		limit = 200
	}

	f := Filter{
		Query: strings.TrimSpace(body.Query), Language: strings.ToLower(strings.TrimSpace(body.Language)),
		Category: strings.ToLower(strings.TrimSpace(body.Category)), Safe: s.resolveSafe(boolPtr(body.Safe)),
		Limit: limit, Skip: int(body.Skip),
	}
	version := ""
	if s.cache != nil {
		version, _ = s.cache.Get(ctx, searchCacheVersionKey).Result()
	}
	key := jokeCacheKey("search", version, f, 0)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}

	loaded, err := s.flight.Do(ctx, key, func() (any, error) {
		return s.store.Search(ctx, f)
	})
	if err != nil {
		return nil, err
	}
	jokes := loaded.([]Joke)
	if jokes == nil {
		jokes = []Joke{}
	}
	out, err := json.Marshal(map[string]any{"count": len(jokes), "jokes": jokes})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		if err := s.cache.Set(ctx, key, out, cacheTTL).Err(); err != nil {
			log.Printf("jokes: cache set failed: %v", err)
		}
	}
	return out, nil
}

// categories lists distinct category names. safe (optional, same
// semantics as random/search) restricts to categories that have at least
// one safe joke; unsafe-only categories only appear when
// JOKES_ALLOW_UNSAFE=true and the caller explicitly passed safe:false.
func (s *Service) categories(ctx context.Context, req []byte) ([]byte, error) {
	if err := s.unavailable(); err != nil {
		return nil, err
	}
	var body struct {
		Safe *flexBool `json:"safe"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	safe := s.resolveSafe(boolPtr(body.Safe))
	cats, err := s.store.Categories(ctx, safe != nil)
	if err != nil {
		return nil, err
	}
	if cats == nil {
		cats = []string{}
	}
	return json.Marshal(map[string]any{"count": len(cats), "categories": cats})
}
