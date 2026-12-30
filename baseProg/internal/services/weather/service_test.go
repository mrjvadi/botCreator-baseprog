package weather

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
)

func testCache(t *testing.T) *redis.Client {
	t.Helper()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	return client
}

// fakeProvider is a scripted weatherProvider double for service-level
// tests (validation, caching, error mapping) that don't need real HTTP —
// internal/services/weather/openmeteo_test.go covers the HTTP client
// against fixture servers.
type fakeProvider struct {
	searchCalls, getByIDCalls, currentCalls, forecastCalls, airQualityCalls int

	searchResult []Location
	searchErr    error

	locationByID Location
	getByIDErr   error

	current    CurrentConditions
	currentErr error

	hourly      HourlyForecast
	daily       DailyForecast
	forecastErr error

	airQuality    AirQuality
	airQualityErr error

	timezone string
	offset   int
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) Search(ctx context.Context, name string, count int, language string) ([]Location, error) {
	f.searchCalls++
	return f.searchResult, f.searchErr
}
func (f *fakeProvider) GetByID(ctx context.Context, id int64) (Location, error) {
	f.getByIDCalls++
	return f.locationByID, f.getByIDErr
}
func (f *fakeProvider) Current(ctx context.Context, lat, lon float64, u Units) (CurrentConditions, string, int, error) {
	f.currentCalls++
	return f.current, f.timezone, f.offset, f.currentErr
}
func (f *fakeProvider) Forecast(ctx context.Context, lat, lon float64, u Units, days int, hourly, daily []string) (HourlyForecast, DailyForecast, string, int, error) {
	f.forecastCalls++
	return f.hourly, f.daily, f.timezone, f.offset, f.forecastErr
}
func (f *fakeProvider) AirQuality(ctx context.Context, lat, lon float64, timezone string, fields []string) (AirQuality, string, int, error) {
	f.airQualityCalls++
	return f.airQuality, f.timezone, f.offset, f.airQualityErr
}

func mustBadRequest(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected core.ErrBadRequest, got %v", err)
	}
}

// --- geocode ---------------------------------------------------------------

func TestGeocodeRequiresName(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	_, err := svc.geocode(context.Background(), []byte(`{}`))
	mustBadRequest(t, err)
}

func TestGeocodeReturnsAmbiguousResults(t *testing.T) {
	fp := &fakeProvider{searchResult: []Location{{ID: 1, Name: "Tehran", Country: "Iran"}, {ID: 2, Name: "Tehran", Country: "Iran", Admin1: "Isfahan"}}}
	svc := &Service{provider: fp}
	out, err := svc.geocode(context.Background(), []byte(`{"name":"Tehran"}`))
	if err != nil {
		t.Fatalf("geocode: %v", err)
	}
	var resp struct {
		Count     int        `json:"count"`
		Locations []Location `json:"locations"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 2 {
		t.Fatalf("count=%d, want 2 ambiguous candidates", resp.Count)
	}
}

func TestGeocodeCachesAcrossCalls(t *testing.T) {
	fp := &fakeProvider{searchResult: []Location{{ID: 1, Name: "Tehran"}}}
	svc := &Service{provider: fp, cache: testCache(t)}
	ctx := context.Background()
	if _, err := svc.geocode(ctx, []byte(`{"name":"Tehran"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.geocode(ctx, []byte(`{"name":"Tehran"}`)); err != nil {
		t.Fatal(err)
	}
	if fp.searchCalls != 1 {
		t.Fatalf("searchCalls=%d, want 1 (second call should hit cache)", fp.searchCalls)
	}
}

// --- lat/lon and location_id resolution -------------------------------------

func TestResolveLocationRejectsOutOfRangeLatLon(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	cases := [][]byte{
		[]byte(`{"lat":"999","lon":"51.4"}`),
		[]byte(`{"lat":"35.7","lon":"999"}`),
		[]byte(`{"lat":"35.7"}`), // lon missing
	}
	for _, body := range cases {
		_, err := svc.current(context.Background(), body)
		mustBadRequest(t, err)
	}
}

func TestResolveLocationRequiresLatLonOrLocationID(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	_, err := svc.current(context.Background(), []byte(`{}`))
	mustBadRequest(t, err)
}

func TestResolveLocationByIDUsesProviderAndCaches(t *testing.T) {
	fp := &fakeProvider{locationByID: Location{ID: 112931, Name: "Tehran", Latitude: 35.69, Longitude: 51.42}, current: CurrentConditions{Temperature: 30, WeatherCode: 0}}
	svc := &Service{provider: fp, cache: testCache(t)}
	ctx := context.Background()
	if _, err := svc.current(ctx, []byte(`{"location_id":"112931"}`)); err != nil {
		t.Fatalf("current: %v", err)
	}
	if _, err := svc.current(ctx, []byte(`{"location_id":"112931"}`)); err != nil {
		t.Fatalf("current: %v", err)
	}
	if fp.getByIDCalls != 1 {
		t.Fatalf("getByIDCalls=%d, want 1 (location lookup should be cached)", fp.getByIDCalls)
	}
}

func TestLatLonTakesPrecedenceOverLocationID(t *testing.T) {
	fp := &fakeProvider{current: CurrentConditions{Temperature: 30, WeatherCode: 0}}
	svc := &Service{provider: fp}
	if _, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","location_id":"999"}`)); err != nil {
		t.Fatalf("current: %v", err)
	}
	if fp.getByIDCalls != 0 {
		t.Fatalf("getByIDCalls=%d, want 0 (lat/lon should win)", fp.getByIDCalls)
	}
}

// --- units -------------------------------------------------------------------

func TestUnitsDefaultAndValidation(t *testing.T) {
	fp := &fakeProvider{current: CurrentConditions{Temperature: 30, WeatherCode: 0}}
	svc := &Service{provider: fp}
	if _, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","temperature_unit":"kelvin"}`)); err == nil {
		t.Fatal("expected error for invalid temperature_unit")
	} else {
		mustBadRequest(t, err)
	}
	if _, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","wind_speed_unit":"lightyear"}`)); err == nil {
		t.Fatal("expected error for invalid wind_speed_unit")
	} else {
		mustBadRequest(t, err)
	}
}

func TestUnitsFahrenheitAndMphAccepted(t *testing.T) {
	fp := &fakeProvider{current: CurrentConditions{Temperature: 86, WeatherCode: 0}}
	svc := &Service{provider: fp}
	out, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","temperature_unit":"fahrenheit","wind_speed_unit":"mph"}`))
	if err != nil {
		t.Fatalf("current: %v", err)
	}
	var resp struct {
		Units Units `json:"units"`
	}
	json.Unmarshal(out, &resp)
	if resp.Units.Temperature != "fahrenheit" || resp.Units.WindSpeed != "mph" {
		t.Fatalf("units not echoed back: %+v", resp.Units)
	}
}

// --- forecast horizon and field allow-list ------------------------------------

func TestForecastCapsAtSixteenDays(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	_, err := svc.forecast(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","days":"17"}`))
	mustBadRequest(t, err)
}

func TestForecastRejectsNegativeDays(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	_, err := svc.forecast(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","days":"-1"}`))
	mustBadRequest(t, err)
}

func TestForecastRejectsUnknownField(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}}
	_, err := svc.forecast(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","hourly":"not_a_real_field"}`))
	mustBadRequest(t, err)
}

func TestForecastDaysWithinRangeReachesProvider(t *testing.T) {
	fp := &fakeProvider{hourly: HourlyForecast{Time: []time.Time{time.Now()}}, daily: DailyForecast{Time: []string{"2026-08-25"}}}
	svc := &Service{provider: fp}
	if _, err := svc.forecast(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","days":"16"}`)); err != nil {
		t.Fatalf("forecast: %v", err)
	}
	if fp.forecastCalls != 1 {
		t.Fatalf("forecastCalls=%d, want 1", fp.forecastCalls)
	}
}

// --- cache key separation -----------------------------------------------------

func TestCurrentCacheKeySeparatesCoordinatesUnitsAndTimezone(t *testing.T) {
	base := currentCacheKey(35.7, 51.4, Units{Temperature: "celsius", WindSpeed: "kmh", Precipitation: "mm", Timezone: "auto"})
	variants := []string{
		currentCacheKey(35.71, 51.4, Units{Temperature: "celsius", WindSpeed: "kmh", Precipitation: "mm", Timezone: "auto"}),
		currentCacheKey(35.7, 51.4, Units{Temperature: "fahrenheit", WindSpeed: "kmh", Precipitation: "mm", Timezone: "auto"}),
		currentCacheKey(35.7, 51.4, Units{Temperature: "celsius", WindSpeed: "mph", Precipitation: "mm", Timezone: "auto"}),
		currentCacheKey(35.7, 51.4, Units{Temperature: "celsius", WindSpeed: "kmh", Precipitation: "mm", Timezone: "Asia/Tehran"}),
	}
	for _, v := range variants {
		if v == base {
			t.Fatalf("cache key collision: %q", v)
		}
	}
}

func TestForecastCacheKeySeparatesFieldsAndDays(t *testing.T) {
	u := Units{Temperature: "celsius", WindSpeed: "kmh", Precipitation: "mm", Timezone: "auto"}
	base := forecastCacheKey(35.7, 51.4, u, 7, []string{"temperature_2m"}, []string{"sunrise"})
	if forecastCacheKey(35.7, 51.4, u, 7, []string{"weather_code"}, []string{"sunrise"}) == base {
		t.Fatal("hourly field change should change the cache key")
	}
	if forecastCacheKey(35.7, 51.4, u, 3, []string{"temperature_2m"}, []string{"sunrise"}) == base {
		t.Fatal("days change should change the cache key")
	}
	// Field order shouldn't matter — same requested set, same key.
	if forecastCacheKey(35.7, 51.4, u, 7, []string{"temperature_2m", "weather_code"}, nil) != forecastCacheKey(35.7, 51.4, u, 7, []string{"weather_code", "temperature_2m"}, nil) {
		t.Fatal("field order should not affect the cache key")
	}
}

// --- provider error mapping ----------------------------------------------------

func TestProviderErrorMapsToBadRequest(t *testing.T) {
	fp := &fakeProvider{currentErr: &providerError{Status: 400, Reason: "Latitude must be in range of -90 to 90°. Given: 999.0."}}
	svc := &Service{provider: fp}
	_, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4"}`))
	mustBadRequest(t, err)
}

func TestProviderNetworkErrorIsNotBadRequest(t *testing.T) {
	fp := &fakeProvider{currentErr: errors.New("connection refused")}
	svc := &Service{provider: fp}
	_, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4"}`))
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.Is(err, core.ErrBadRequest) {
		t.Fatal("a network/5xx failure must not be reported as a 400")
	}
}

// --- Redis-unavailable behavior (fail open) -------------------------------------

func TestFailsOpenWhenRedisUnavailable(t *testing.T) {
	fp := &fakeProvider{current: CurrentConditions{Temperature: 30, WeatherCode: 0}}
	svc := &Service{provider: fp, cache: nil} // nil cache == Redis unreachable at startup
	if _, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4"}`)); err != nil {
		t.Fatalf("current should still serve fresh data with no cache: %v", err)
	}
	if fp.currentCalls != 1 {
		t.Fatalf("currentCalls=%d, want 1", fp.currentCalls)
	}
}

// --- air-quality endpoint gating ------------------------------------------------

func TestAirQualityEndpointOnlyRegisteredWhenEnabled(t *testing.T) {
	disabled := &Service{provider: &fakeProvider{}, airQualityEnabled: false}
	for _, ep := range disabled.Endpoints() {
		if ep.Name == "air-quality" {
			t.Fatal("air-quality must not be registered by default")
		}
	}
	enabled := &Service{provider: &fakeProvider{}, airQualityEnabled: true}
	found := false
	for _, ep := range enabled.Endpoints() {
		if ep.Name == "air-quality" {
			found = true
		}
	}
	if !found {
		t.Fatal("air-quality must be registered when enabled")
	}
}

func TestAirQualityFieldAllowList(t *testing.T) {
	svc := &Service{provider: &fakeProvider{}, airQualityEnabled: true}
	_, err := svc.airQuality(context.Background(), []byte(`{"lat":"35.7","lon":"51.4","fields":"not_a_real_pollutant"}`))
	mustBadRequest(t, err)
}

// --- weather codes ---------------------------------------------------------------

func TestWeatherTextNeverDropsUnknownCode(t *testing.T) {
	if got := weatherText(12345); got == "" {
		t.Fatal("unknown weather code must still produce a label")
	}
}

func TestForecastAndCurrentCarryDisclaimer(t *testing.T) {
	fp := &fakeProvider{current: CurrentConditions{Temperature: 30, WeatherCode: 0}}
	svc := &Service{provider: fp}
	out, err := svc.current(context.Background(), []byte(`{"lat":"35.7","lon":"51.4"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Disclaimer string `json:"disclaimer"`
	}
	json.Unmarshal(out, &resp)
	if resp.Disclaimer == "" {
		t.Fatal("expected a non-empty non-emergency disclaimer")
	}
}
