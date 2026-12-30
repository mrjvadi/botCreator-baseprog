package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(server *httptest.Server) *openMeteoClient {
	return &openMeteoClient{forecastURL: server.URL, geocodeURL: server.URL, airQualityURL: server.URL, http: server.Client(), retryBase: time.Millisecond}
}

func TestSearchReturnsAmbiguousResultsAndDropsMalformed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[
			{"id":112931,"name":"Tehran","latitude":35.69439,"longitude":51.42151,"country":"Iran","country_code":"IR","timezone":"Asia/Tehran"},
			{"id":418446,"name":"Tehran","latitude":32.70328,"longitude":51.15381,"country":"Iran","country_code":"IR","timezone":"Asia/Tehran"},
			{"id":0,"name":"","latitude":999,"longitude":0}
		]}`))
	}))
	defer server.Close()
	locations, err := testClient(server).Search(context.Background(), "Tehran", 5, "en")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(locations) != 2 {
		t.Fatalf("expected 2 ambiguous results with the malformed one dropped, got %d: %+v", len(locations), locations)
	}
	if locations[0].ID == locations[1].ID {
		t.Fatalf("expected distinct ambiguous candidates, got same ID twice: %+v", locations)
	}
}

func TestSearchNoResultsIsNotAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"generationtime_ms":0.1}`))
	}))
	defer server.Close()
	locations, err := testClient(server).Search(context.Background(), "zzzznotacity", 5, "en")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(locations) != 0 {
		t.Fatalf("expected 0 results, got %d", len(locations))
	}
}

func TestGetByIDReturnsProviderErrorOnUnknownID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":true,"reason":"Location ID not found."}`))
	}))
	defer server.Close()
	_, err := testClient(server).GetByID(context.Background(), 1)
	pe, ok := asProviderError(err)
	if !ok {
		t.Fatalf("expected *providerError, got %v (%T)", err, err)
	}
	if pe.Status != http.StatusBadRequest || pe.Reason != "Location ID not found." {
		t.Fatalf("unexpected providerError: %+v", pe)
	}
}

func TestGetJSONRetries429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error":true,"reason":"rate limited"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	var out struct {
		OK bool `json:"ok"`
	}
	if err := testClient(server).getJSON(context.Background(), server.URL, "/x", url.Values{}, &out); err != nil || !out.OK {
		t.Fatalf("getJSON=%+v err=%v", out, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d, want 2", calls.Load())
	}
}

func TestGetJSONDoesNotRetry400(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":true,"reason":"Latitude must be in range of -90 to 90°. Given: 999.0."}`))
	}))
	defer server.Close()
	var out any
	err := testClient(server).getJSON(context.Background(), server.URL, "/forecast", url.Values{}, &out)
	if err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, want 1 (400 must not be retried)", calls.Load())
	}
}

func TestGetJSONRejectsMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"broken"`)) }))
	defer server.Close()
	var out any
	if err := testClient(server).getJSON(context.Background(), server.URL, "/x", url.Values{}, &out); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestCurrentParsesUnitsAndWeatherCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("temperature_unit"); got != "fahrenheit" {
			t.Errorf("temperature_unit=%q", got)
		}
		if got := r.URL.Query().Get("wind_speed_unit"); got != "mph" {
			t.Errorf("wind_speed_unit=%q", got)
		}
		w.Write([]byte(`{"timezone":"Asia/Tehran","utc_offset_seconds":12600,"current":{"time":"2026-08-25T21:15","temperature_2m":82.9,"relative_humidity_2m":20,"apparent_temperature":80,"is_day":0,"precipitation":0,"weather_code":0,"wind_speed_10m":3.8,"wind_direction_10m":21}}`))
	}))
	defer server.Close()
	units := Units{Temperature: "fahrenheit", WindSpeed: "mph", Precipitation: "inch", Timezone: "auto"}
	cur, tz, offset, err := testClient(server).Current(context.Background(), 35.69, 51.42, units)
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if cur.Temperature != 82.9 || cur.WeatherCode != 0 || cur.WeatherText != "clear sky" || cur.IsDay {
		t.Fatalf("unexpected current: %+v", cur)
	}
	if tz != "Asia/Tehran" || offset != 12600 {
		t.Fatalf("tz=%q offset=%d", tz, offset)
	}
	if !cur.Time.Equal(time.Date(2026, 8, 25, 21, 15, 0, 0, time.FixedZone("", 12600))) {
		t.Fatalf("unexpected time: %v", cur.Time)
	}
}

func TestCurrentRejectsMalformedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"timezone":"UTC","utc_offset_seconds":0,"current":{"time":"2026-08-25T21:15"}}`))
	}))
	defer server.Close()
	if _, _, _, err := testClient(server).Current(context.Background(), 35.69, 51.42, Units{}); err == nil {
		t.Fatal("expected malformed-response error when temperature/weather_code are missing")
	}
}

func TestForecastPopulatesOnlyRequestedFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("forecast_days"); got != "3" {
			t.Errorf("forecast_days=%q", got)
		}
		w.Write([]byte(`{"timezone":"Asia/Tehran","utc_offset_seconds":12600,
			"hourly":{"time":["2026-08-25T00:00","2026-08-25T01:00"],"temperature_2m":[28.4,28.0],"weather_code":[0,1]},
			"daily":{"time":["2026-08-25","2026-08-26"],"sunrise":["2026-08-25T05:50","2026-08-26T05:51"],"sunset":["2026-08-25T19:20","2026-08-26T19:19"]}}`))
	}))
	defer server.Close()
	hf, df, tz, _, err := testClient(server).Forecast(context.Background(), 35.69, 51.42, Units{}, 3, []string{"temperature_2m", "weather_code"}, []string{"sunrise", "sunset"})
	if err != nil {
		t.Fatalf("Forecast: %v", err)
	}
	if tz != "Asia/Tehran" {
		t.Fatalf("tz=%q", tz)
	}
	if len(hf.Temperature) != 2 || hf.WeatherText[1] != "mainly clear" {
		t.Fatalf("unexpected hourly: %+v", hf)
	}
	if hf.PrecipitationProbability != nil {
		t.Fatalf("expected precipitation_probability to stay nil (not requested), got %v", hf.PrecipitationProbability)
	}
	if len(df.Sunrise) != 2 || df.TemperatureMax != nil {
		t.Fatalf("unexpected daily: %+v", df)
	}
}

func TestAirQualityParsesFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"timezone":"Asia/Tehran","utc_offset_seconds":12600,"current":{"time":"2026-08-25T20:30","us_aqi":95,"pm2_5":29.3,"pm10":33.2,"ozone":42.0}}`))
	}))
	defer server.Close()
	aq, tz, _, err := testClient(server).AirQuality(context.Background(), 35.7, 51.4, "auto", []string{"us_aqi", "pm2_5", "pm10", "ozone"})
	if err != nil {
		t.Fatalf("AirQuality: %v", err)
	}
	if aq.USAQI != 95 || aq.PM2_5 != 29.3 || tz != "Asia/Tehran" {
		t.Fatalf("unexpected air quality: %+v tz=%q", aq, tz)
	}
}

func asProviderError(err error) (*providerError, bool) {
	pe, ok := err.(*providerError)
	return pe, ok
}
