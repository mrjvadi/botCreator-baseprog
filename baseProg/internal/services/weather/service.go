// Package weather is a request-driven weather service: geocoding, current
// conditions, forecasts, and an optional air-quality lookup, backed by
// Open-Meteo's keyless APIs. Unlike currency/news/movies it has no
// background agent and no MongoDB — Redis is used purely as a response
// cache (see plans/011-weather-service.md's Scope). Every response carries
// a non-emergency disclaimer: this is model forecast data, not a
// certified observation or alert source.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/providerhttp"
)

// Publisher mirrors currency/news/movies's Publisher shape. Nothing in
// this service publishes events today — there's no background agent to
// publish from — but Config keeps the same shape as every other service
// per this repo's convention (see internal/services/currency/service.go's
// Config doc comment).
type Publisher func(subject string, data []byte)

// Config combines this service's own typed settings with the runtime
// handles main.go builds once and injects (see currency's Config for
// the convention this follows). No Mongo field — weather has no store
// beyond its Redis response cache.
type Config struct {
	platformconfig.WeatherConfig
	Redis   *redis.Client
	Publish Publisher
}

// Cache TTLs are fixed per the plan (step 4), not env-configurable — same
// choice currency/news make for their own cache TTLs.
const (
	geocodeCacheTTL    = 24 * time.Hour
	currentCacheTTL    = 5 * time.Minute
	forecastCacheTTL   = 15 * time.Minute
	airQualityCacheTTL = 15 * time.Minute
)

type Service struct {
	provider          weatherProvider
	cache             *redis.Client // nil disables caching — see newCacheClient
	airQualityEnabled bool
}

func New(cfg Config) *Service {
	providerName := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if providerName != "" && providerName != "open-meteo" {
		log.Printf("weather: unknown WEATHER_PROVIDER %q; only open-meteo is implemented, falling back to it", providerName)
	}
	client := &openMeteoClient{
		forecastURL:   cfg.OpenMeteoBaseURL,
		geocodeURL:    cfg.GeocodingURL,
		airQualityURL: cfg.AirQualityURL,
		http:          providerhttp.Client(&http.Client{Timeout: cfg.Timeout}),
		retryBase:     200 * time.Millisecond,
	}
	return &Service{
		provider:          client,
		cache:             cfg.Redis,
		airQualityEnabled: cfg.AirQualityEnabled,
	}
}

func (s *Service) cacheSet(ctx context.Context, key string, out []byte, ttl time.Duration) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Set(ctx, key, out, ttl).Err(); err != nil {
		log.Printf("weather: cache set failed: %v", err)
	}
}

func (s *Service) Name() string    { return "weather" }
func (s *Service) Version() string { return "v1" }

// Agents returns nil: weather is request-driven only, with no background
// fetch loop (plan Scope: "This service is request-driven with NO
// background agent").
func (s *Service) Agents() []core.Agent { return nil }

func (s *Service) Endpoints() []core.Endpoint {
	eps := []core.Endpoint{
		{Name: "geocode", Handler: s.geocode},
		{Name: "current", Handler: s.current},
		{Name: "forecast", Handler: s.forecast},
	}
	if s.airQualityEnabled {
		eps = append(eps, core.Endpoint{Name: "air-quality", Handler: s.airQuality})
	}
	return eps
}

// --- flexible JSON scalars -------------------------------------------------
//
// HTTP GET requests fold query params into the request body as strings
// (see httpapi.buildRequest), while NATS/direct JSON callers naturally
// send real numbers. These accept either, mirroring
// internal/services/movies/service.go's flexInt / internal/services/news's
// flexInt — each service keeps its own copy, no shared package.

type flexInt int

func (n *flexInt) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = 0
		return nil
	}
	s := strings.Trim(string(b), `"`)
	if s == "" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("flexInt: %q is not a number: %w", s, err)
	}
	*n = flexInt(v)
	return nil
}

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
		return fmt.Errorf("flexInt64: %q is not a number: %w", s, err)
	}
	*n = flexInt64(v)
	return nil
}

type flexFloat float64

func (n *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" {
		return fmt.Errorf("flexFloat: empty value")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("flexFloat: %q is not a finite number", s)
	}
	*n = flexFloat(v)
	return nil
}

// --- provider error mapping ------------------------------------------------

// mapProviderError turns a *providerError (Open-Meteo's own 4xx, e.g. an
// out-of-range coordinate or unknown timezone we didn't already catch) into
// a core.ErrBadRequest; anything else (network failure, malformed decode,
// exhausted retries against a 5xx) is left as-is and becomes a 500 in the
// transport layer.
// mapProviderError maps by provider status (E2-P1-01): 4xx input (except
// 404 place and 429) is a 400, 404 is not-found, and 429/5xx/network is
// an internal unavailable error. The raw provider reason only ever goes
// to the internal log, truncated, never to the customer.
func (s *Service) mapProviderError(err error) error {
	var pe *providerError
	if errors.As(err, &pe) {
		reason := pe.Reason
		if len(reason) > 200 {
			reason = reason[:200]
		}
		log.Printf("weather: provider status %d: %s", pe.Status, reason)
		switch {
		case pe.Status == http.StatusNotFound:
			return fmt.Errorf("%w: location not found", core.ErrNotFound)
		case pe.Status >= 400 && pe.Status < 500 && pe.Status != http.StatusTooManyRequests:
			return fmt.Errorf("%w: invalid weather request", core.ErrBadRequest)
		default:
			return errors.New("weather provider unavailable")
		}
	}
	log.Printf("weather: provider unavailable: %v", err)
	return errors.New("weather provider unavailable")
}

// --- shared request pieces --------------------------------------------------

// locationRequest is embedded by current/forecast/air-quality: accept
// either a validated lat/lon pair or a location ID a prior "geocode" call
// returned — never an arbitrary provider URL (plan step 3 / STOP
// conditions). If both are present, lat/lon wins.
type locationRequest struct {
	Lat        *flexFloat `json:"lat"`
	Lon        *flexFloat `json:"lon"`
	LocationID flexInt64  `json:"location_id"`
}

func (s *Service) resolveLocation(ctx context.Context, r locationRequest) (lat, lon float64, err error) {
	if r.Lat != nil || r.Lon != nil {
		if r.Lat == nil || r.Lon == nil {
			return 0, 0, fmt.Errorf("%w: \"lat\" and \"lon\" must be given together", core.ErrBadRequest)
		}
		lat, lon = float64(*r.Lat), float64(*r.Lon)
		if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
			return 0, 0, fmt.Errorf("%w: \"lat\" and \"lon\" must be finite numbers", core.ErrBadRequest)
		}
		if lat < -90 || lat > 90 {
			return 0, 0, fmt.Errorf("%w: \"lat\" must be between -90 and 90", core.ErrBadRequest)
		}
		if lon < -180 || lon > 180 {
			return 0, 0, fmt.Errorf("%w: \"lon\" must be between -180 and 180", core.ErrBadRequest)
		}
		return lat, lon, nil
	}
	if r.LocationID > 0 {
		loc, err := s.locationByID(ctx, int64(r.LocationID))
		if err != nil {
			return 0, 0, err
		}
		return loc.Latitude, loc.Longitude, nil
	}
	return 0, 0, fmt.Errorf("%w: provide \"lat\" and \"lon\", or a \"location_id\" from geocode", core.ErrBadRequest)
}

// locationByID resolves a geocode-returned ID back to coordinates,
// caching the result for geocodeCacheTTL — identical data, identical
// lifetime to a geocode search result.
func (s *Service) locationByID(ctx context.Context, id int64) (Location, error) {
	key := fmt.Sprintf("weather:location:%d", id)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			var loc Location
			if err := json.Unmarshal(cached, &loc); err == nil {
				return loc, nil
			}
		}
	}
	loc, err := s.provider.GetByID(ctx, id)
	if err != nil {
		return Location{}, s.mapProviderError(err)
	}
	if out, err := json.Marshal(loc); err == nil && s.cache != nil {
		s.cacheSet(ctx, key, out, geocodeCacheTTL)
	}
	return loc, nil
}

// unitsRequest is embedded by current/forecast: explicit units only, each
// validated against a small allow-list and always echoed back in the
// response (see Units) so a caller never has to guess what a number means.
type unitsRequest struct {
	TemperatureUnit   string `json:"temperature_unit"`
	WindSpeedUnit     string `json:"wind_speed_unit"`
	PrecipitationUnit string `json:"precipitation_unit"`
	Timezone          string `json:"timezone"`
}

var (
	validTemperatureUnits   = map[string]bool{"celsius": true, "fahrenheit": true}
	validWindSpeedUnits     = map[string]bool{"kmh": true, "mph": true, "ms": true, "kn": true}
	validPrecipitationUnits = map[string]bool{"mm": true, "inch": true}
)

func (r unitsRequest) units() (Units, error) {
	tu := strings.ToLower(strings.TrimSpace(r.TemperatureUnit))
	if tu == "" {
		tu = "celsius"
	}
	if !validTemperatureUnits[tu] {
		return Units{}, fmt.Errorf("%w: invalid \"temperature_unit\" (want celsius or fahrenheit)", core.ErrBadRequest)
	}
	wu := strings.ToLower(strings.TrimSpace(r.WindSpeedUnit))
	if wu == "" {
		wu = "kmh"
	}
	if !validWindSpeedUnits[wu] {
		return Units{}, fmt.Errorf("%w: invalid \"wind_speed_unit\" (want kmh, mph, ms, or kn)", core.ErrBadRequest)
	}
	pu := strings.ToLower(strings.TrimSpace(r.PrecipitationUnit))
	if pu == "" {
		pu = "mm"
	}
	if !validPrecipitationUnits[pu] {
		return Units{}, fmt.Errorf("%w: invalid \"precipitation_unit\" (want mm or inch)", core.ErrBadRequest)
	}
	tz, err := normalizeTimezone(r.Timezone)
	if err != nil {
		return Units{}, err
	}
	return Units{Temperature: tu, WindSpeed: wu, Precipitation: pu, Timezone: tz}, nil
}

func normalizeTimezone(raw string) (string, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		tz = "auto"
	}
	if !isValidToken(tz, 64) {
		return "", fmt.Errorf("%w: invalid \"timezone\"", core.ErrBadRequest)
	}
	return tz, nil
}

// isValidToken restricts a caller-supplied identifier (timezone name,
// language tag) to a conservative character set before it goes into a
// provider query string — not because url.Values would mishandle anything
// else, but to fail closed on garbage input rather than forward it.
func isValidLanguage(s string) bool {
	if s == "" || len(s) > 35 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_':
		default:
			return false
		}
	}
	return true
}

func isValidToken(s string, maxLen int) bool {
	if s == "" || len(s) > maxLen {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '/' || r == '_' || r == '-' || r == '+':
		default:
			return false
		}
	}
	return true
}

// --- cache keys --------------------------------------------------------
//
// Every key folds in normalized coordinates (rounded to 4 decimals, ~11m —
// enough to dedupe near-identical requests without conflating different
// places), units, timezone, and (for forecast/air-quality) the requested
// fields, so two requests that differ in any of those never collide (plan
// step 4).

func normalizedCoord(v float64) string {
	return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', 4, 64)
}

func sortedJoin(fields []string) string {
	cp := append([]string(nil), fields...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

func geocodeCacheKey(name string, count int, language string) string {
	v := url.Values{}
	v.Set("name", strings.ToLower(name))
	v.Set("count", strconv.Itoa(count))
	v.Set("language", language)
	return "weather:geocode:" + v.Encode()
}

func currentCacheKey(lat, lon float64, u Units) string {
	v := url.Values{}
	v.Set("lat", normalizedCoord(lat))
	v.Set("lon", normalizedCoord(lon))
	v.Set("tu", u.Temperature)
	v.Set("wu", u.WindSpeed)
	v.Set("pu", u.Precipitation)
	v.Set("tz", u.Timezone)
	return "weather:current:" + v.Encode()
}

func forecastCacheKey(lat, lon float64, u Units, days int, hourly, daily []string) string {
	v := url.Values{}
	v.Set("lat", normalizedCoord(lat))
	v.Set("lon", normalizedCoord(lon))
	v.Set("tu", u.Temperature)
	v.Set("wu", u.WindSpeed)
	v.Set("pu", u.Precipitation)
	v.Set("tz", u.Timezone)
	v.Set("days", strconv.Itoa(days))
	v.Set("hourly", sortedJoin(hourly))
	v.Set("daily", sortedJoin(daily))
	return "weather:forecast:" + v.Encode()
}

func airQualityCacheKey(lat, lon float64, timezone string, fields []string) string {
	v := url.Values{}
	v.Set("lat", normalizedCoord(lat))
	v.Set("lon", normalizedCoord(lon))
	v.Set("tz", timezone)
	v.Set("fields", sortedJoin(fields))
	return "weather:air-quality:" + v.Encode()
}

// --- field allow-lists ---------------------------------------------------
//
// hourly/daily/air-quality "fields" are validated against a fixed
// allow-list rather than passed through verbatim: this keeps the response
// shape predictable and stops the endpoint from being used to probe
// arbitrary Open-Meteo query variables.

var hourlyFieldsAllowed = map[string]bool{
	"temperature_2m": true, "precipitation_probability": true, "precipitation": true,
	"weather_code": true, "relative_humidity_2m": true, "wind_speed_10m": true,
}
var dailyFieldsAllowed = map[string]bool{
	"weather_code": true, "temperature_2m_max": true, "temperature_2m_min": true,
	"sunrise": true, "sunset": true, "precipitation_sum": true,
}
var airQualityFieldsAllowed = map[string]bool{
	"us_aqi": true, "european_aqi": true, "pm2_5": true, "pm10": true,
	"ozone": true, "carbon_monoxide": true, "nitrogen_dioxide": true, "sulphur_dioxide": true,
}

const (
	defaultHourlyFields     = "temperature_2m,precipitation_probability,weather_code"
	defaultDailyFields      = "weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset"
	defaultAirQualityFields = "us_aqi,pm2_5,pm10,ozone"
)

func parseFields(raw, def string, allowed map[string]bool) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = def
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if !allowed[p] {
			return nil, fmt.Errorf("%w: unknown field %q", core.ErrBadRequest, p)
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: at least one field is required", core.ErrBadRequest)
	}
	return out, nil
}

// --- endpoints -------------------------------------------------------------

// geocode resolves a place name to candidate locations:
// {"name": "Tehran", "count": 5, "language": "en"}. Ambiguous names return
// multiple results (see openMeteoClient.Search's doc comment); the caller
// picks one and can replay its "id" as "location_id" on current/forecast.
// Cached geocodeCacheTTL.
func (s *Service) geocode(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Name     string  `json:"name"`
		Count    flexInt `json:"count"`
		Language string  `json:"language"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	name := strings.TrimSpace(body.Name)
	if len(name) > 100 {
		return nil, fmt.Errorf("%w: \"name\" is too long", core.ErrBadRequest)
	}
	if name == "" {
		return nil, fmt.Errorf("%w: missing \"name\"", core.ErrBadRequest)
	}
	count := int(body.Count)
	if count <= 0 {
		count = 10
	}
	if count > 50 {
		count = 50
	}
	language := strings.ToLower(strings.TrimSpace(body.Language))
	if language == "" {
		language = "en"
	}
	if !isValidLanguage(language) {
		return nil, fmt.Errorf("%w: invalid \"language\"", core.ErrBadRequest)
	}

	key := geocodeCacheKey(name, count, language)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}
	locations, err := s.provider.Search(ctx, name, count, language)
	if err != nil {
		return nil, s.mapProviderError(err)
	}
	if locations == nil {
		locations = []Location{}
	}
	out, err := json.Marshal(map[string]any{"count": len(locations), "locations": locations})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cacheSet(ctx, key, out, geocodeCacheTTL)
	}
	return out, nil
}

// current returns current conditions for a location:
// {"lat": 35.7, "lon": 51.4} or {"location_id": 112931}, plus optional
// unit overrides. Cached currentCacheTTL.
func (s *Service) current(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		locationRequest
		unitsRequest
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	lat, lon, err := s.resolveLocation(ctx, body.locationRequest)
	if err != nil {
		return nil, err
	}
	units, err := body.unitsRequest.units()
	if err != nil {
		return nil, err
	}

	key := currentCacheKey(lat, lon, units)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return echoCoords(cached, lat, lon), nil
		}
	}
	conditions, timezone, offset, err := s.provider.Current(ctx, lat, lon, units)
	if err != nil {
		return nil, s.mapProviderError(err)
	}
	units.Timezone = timezone
	out, err := json.Marshal(map[string]any{
		"latitude": lat, "longitude": lon,
		"timezone": timezone, "utc_offset_seconds": offset,
		"units":      units,
		"current":    conditions,
		"disclaimer": disclaimer,
	})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cacheSet(ctx, key, out, currentCacheTTL)
	}
	return out, nil
}

// forecast returns hourly/daily forecasts for a location:
// {"lat":.., "lon":.., "days": 5, "hourly": "temperature_2m,weather_code",
// "daily": "weather_code,sunrise,sunset"}. "days" is clamped to [1, 16] —
// Open-Meteo's own maximum horizon. Cached forecastCacheTTL.
func (s *Service) forecast(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		locationRequest
		unitsRequest
		Days   flexInt `json:"days"`
		Hourly string  `json:"hourly"`
		Daily  string  `json:"daily"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	lat, lon, err := s.resolveLocation(ctx, body.locationRequest)
	if err != nil {
		return nil, err
	}
	units, err := body.unitsRequest.units()
	if err != nil {
		return nil, err
	}
	if body.Days < 0 {
		return nil, fmt.Errorf("%w: \"days\" must not be negative", core.ErrBadRequest)
	}
	days := int(body.Days)
	if days == 0 {
		days = 7
	}
	if days > 16 {
		return nil, fmt.Errorf("%w: \"days\" must not exceed 16 (Open-Meteo's maximum horizon)", core.ErrBadRequest)
	}
	hourly, err := parseFields(body.Hourly, defaultHourlyFields, hourlyFieldsAllowed)
	if err != nil {
		return nil, err
	}
	daily, err := parseFields(body.Daily, defaultDailyFields, dailyFieldsAllowed)
	if err != nil {
		return nil, err
	}

	key := forecastCacheKey(lat, lon, units, days, hourly, daily)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return echoCoords(cached, lat, lon), nil
		}
	}
	hf, df, timezone, offset, err := s.provider.Forecast(ctx, lat, lon, units, days, hourly, daily)
	if err != nil {
		return nil, s.mapProviderError(err)
	}
	units.Timezone = timezone
	out, err := json.Marshal(map[string]any{
		"latitude": lat, "longitude": lon,
		"timezone": timezone, "utc_offset_seconds": offset,
		"units": units, "days": days,
		"hourly":     hf,
		"daily":      df,
		"disclaimer": disclaimer,
	})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cacheSet(ctx, key, out, forecastCacheTTL)
	}
	return out, nil
}

// airQuality returns current air-quality readings for a location. Only
// registered as an endpoint when WEATHER_ENABLE_AIR_QUALITY=true (see
// Endpoints) — the adapter is "disabled unless requested" per the plan's
// Sources section.
func (s *Service) airQuality(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		locationRequest
		Timezone string `json:"timezone"`
		Fields   string `json:"fields"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	lat, lon, err := s.resolveLocation(ctx, body.locationRequest)
	if err != nil {
		return nil, err
	}
	timezone, err := normalizeTimezone(body.Timezone)
	if err != nil {
		return nil, err
	}
	fields, err := parseFields(body.Fields, defaultAirQualityFields, airQualityFieldsAllowed)
	if err != nil {
		return nil, err
	}

	key := airQualityCacheKey(lat, lon, timezone, fields)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return echoCoords(cached, lat, lon), nil
		}
	}
	aq, resolvedTimezone, offset, err := s.provider.AirQuality(ctx, lat, lon, timezone, fields)
	if err != nil {
		return nil, s.mapProviderError(err)
	}
	out, err := json.Marshal(map[string]any{
		"latitude": lat, "longitude": lon,
		"timezone": resolvedTimezone, "utc_offset_seconds": offset,
		"air_quality": aq,
		"disclaimer":  disclaimer,
	})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cacheSet(ctx, key, out, airQualityCacheTTL)
	}
	return out, nil
}

// echoCoords rewrites a cached response's latitude/longitude to the
// current caller's exact coordinates: the cache key rounds to 4
// decimals, so without this the second caller would receive the first
// caller's coordinates (E2-P2-18).
func echoCoords(cached []byte, lat, lon float64) []byte {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(cached, &m); err != nil {
		return cached
	}
	latJSON, _ := json.Marshal(lat)
	lonJSON, _ := json.Marshal(lon)
	m["latitude"] = latJSON
	m["longitude"] = lonJSON
	out, err := json.Marshal(m)
	if err != nil {
		return cached
	}
	return out
}
