package weather

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"baseprog/internal/core"
)

func TestWave1ProviderErrorMapping(t *testing.T) {
	s := &Service{}
	cases := []struct {
		status int
		want   error
	}{
		{400, core.ErrBadRequest}, {404, core.ErrNotFound},
		{429, nil}, {500, nil}, {503, nil},
	}
	for _, c := range cases {
		err := s.mapProviderError(&providerError{Status: c.status, Reason: "raw-secret-reason"})
		if strings.Contains(err.Error(), "raw-secret-reason") {
			t.Fatalf("status %d leaked reason: %v", c.status, err)
		}
		if c.want != nil && !errors.Is(err, c.want) {
			t.Fatalf("status %d: %v want %v", c.status, err, c.want)
		}
		if c.want == nil && (errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "unavailable")) {
			t.Fatalf("status %d outage mapped wrong: %v", c.status, err)
		}
	}
}

func TestWave1NaNInfRejected(t *testing.T) {
	s := &Service{}
	for _, raw := range []string{
		`{"lat":"NaN","lon":51}`, `{"lat":35,"lon":"+Inf"}`,
		`{"lat":"-Inf","lon":51}`,
	} {
		if _, err := s.current(context.Background(), []byte(raw)); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s: err=%v", raw, err)
		}
	}
}

func TestWave1EchoCoordsAndKnownHost(t *testing.T) {
	out := echoCoords([]byte(`{"latitude":1,"longitude":2,"current":{}}`), 35.123456, 51.654321)
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil || m["latitude"] != 35.123456 {
		t.Fatalf("echo coords: %s %v", out, err)
	}
	c := &openMeteoClient{forecastURL: "https://api.open-meteo.com.evil.com/v1", http: http.DefaultClient}
	if _, _, _, err := c.Current(context.Background(), 35, 51, Units{Timezone: "auto"}); err == nil {
		t.Fatal("unknown host accepted")
	}
	c.forecastURL = "http://api.open-meteo.com/v1"
	if _, _, _, err := c.Current(context.Background(), 35, 51, Units{Timezone: "auto"}); err == nil {
		t.Fatal("http known host accepted")
	}
}

func TestWave1ForecastNullSeriesRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"timezone":"Asia/Tehran","utc_offset_seconds":12600,"hourly":{"time":["2027-01-01T00:00"],"temperature_2m":[null],"weather_code":[0]},"daily":{"time":["2027-01-01"],"weather_code":[0]}}`))
	}))
	defer server.Close()
	c := &openMeteoClient{forecastURL: server.URL, http: server.Client(), retryBase: 1}
	_, _, _, _, err := c.Forecast(context.Background(), 35, 51, Units{Timezone: "auto"}, 1, []string{"temperature_2m"}, []string{"weather_code"})
	if err == nil {
		t.Fatal("null temperature accepted as 0")
	}
}

func TestWave1ForecastRecordMeasurement(t *testing.T) {
	hourly := HourlyForecast{Temperature: make([]float64, 384), WeatherCode: make([]int, 384)}
	parallel, _ := json.Marshal(hourly)
	type point struct {
		Temperature float64 `json:"temperature"`
		WeatherCode int     `json:"weather_code"`
	}
	points := make([]point, 384)
	objects, _ := json.Marshal(points)
	t.Logf("weather forecast 384 points: parallel=%d bytes objects=%d bytes saving=%d", len(parallel), len(objects), len(objects)-len(parallel))
	if len(parallel) >= len(objects) {
		t.Fatal("parallel arrays not smaller")
	}
}
