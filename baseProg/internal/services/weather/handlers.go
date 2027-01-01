package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baseprog/internal/core"
)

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
	type forecastResult struct {
		hf, df   any
		timezone string
		offset   int
	}
	loaded, err := s.flight.Do(ctx, key, func() (any, error) {
		hf, df, tz, off, err := s.provider.Forecast(ctx, lat, lon, units, days, hourly, daily)
		if err != nil {
			return nil, err
		}
		return forecastResult{hf, df, tz, off}, nil
	})
	if err != nil {
		return nil, s.mapProviderError(err)
	}
	res := loaded.(forecastResult)
	hf, df, timezone, offset := res.hf, res.df, res.timezone, res.offset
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
