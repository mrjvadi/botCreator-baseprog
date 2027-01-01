package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"baseprog/internal/platform/providerhttp"
)

// weatherProvider is the seam the plan reserves for a future licensed
// fallback ("Provider interface permits a licensed fallback later") — only
// Open-Meteo (openMeteoClient) implements it today.
type weatherProvider interface {
	Name() string
	Search(ctx context.Context, name string, count int, language string) ([]Location, error)
	GetByID(ctx context.Context, id int64) (Location, error)
	Current(ctx context.Context, lat, lon float64, u Units) (CurrentConditions, string, int, error)
	Forecast(ctx context.Context, lat, lon float64, u Units, days int, hourly, daily []string) (HourlyForecast, DailyForecast, string, int, error)
	AirQuality(ctx context.Context, lat, lon float64, timezone string, fields []string) (AirQuality, string, int, error)
}

// providerError carries the provider's own HTTP status and reason string
// (Open-Meteo replies with {"error":true,"reason":"..."} and a 4xx status
// for bad input such as an out-of-range coordinate or unknown timezone).
// service.go inspects Status to decide whether this maps to a 400 (bad
// input, even if we failed to catch it during our own validation) or a
// 500 (provider-side/network failure).
type providerError struct {
	Status int
	Reason string
}

func (e *providerError) Error() string {
	return fmt.Sprintf("open-meteo: %s (status %d)", e.Reason, e.Status)
}

type openMeteoClient struct {
	forecastURL, geocodeURL, airQualityURL string
	http                                   *http.Client
	retryBase                              time.Duration
}

func (c *openMeteoClient) Name() string { return "open-meteo" }

// getJSON performs a bounded-retry GET against one of Open-Meteo's hosts.
// Network errors and 429/5xx responses are retried with exponential
// backoff (like movies/tmdb.go's getJSON); a 4xx response is a client-side
// problem (bad coordinates, unknown timezone, ...) and is returned
// immediately as a *providerError without retrying.
var weatherHosts = []string{"api.open-meteo.com", "geocoding-api.open-meteo.com", "air-quality-api.open-meteo.com"}

func (c *openMeteoClient) getJSON(ctx context.Context, baseURL, path string, q url.Values, out any) error {
	if !providerhttp.ValidBase(baseURL, weatherHosts...) {
		return errors.New("open-meteo: base URL is not https on a known host")
	}
	u, err := url.Parse(strings.TrimRight(baseURL, "/") + path)
	if err != nil {
		return fmt.Errorf("invalid open-meteo base URL: %w", err)
	}
	u.RawQuery = q.Encode()

	var last error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := providerhttp.Client(c.http).Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("open-meteo request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 2<<20 {
				return errors.New("open-meteo response too large")
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if err := json.Unmarshal(body, out); err != nil {
					return fmt.Errorf("open-meteo decode: %w", err)
				}
				return nil
			}
			var envelope struct {
				Error  bool   `json:"error"`
				Reason string `json:"reason"`
			}
			json.Unmarshal(body, &envelope)
			reason := envelope.Reason
			if reason == "" {
				reason = fmt.Sprintf("unexpected status %d", resp.StatusCode)
			}
			last = &providerError{Status: resp.StatusCode, Reason: reason}
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return last
			}
			if attempt < 3 {
				if err := providerhttp.Wait(ctx, providerhttp.RetryAfter(resp.Header)); err != nil {
					return err
				}
			}
		}
		if attempt < 3 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 100 * time.Millisecond
			}
			delay *= time.Duration(1 << attempt)
			if err := waitContext(ctx, delay); err != nil {
				return err
			}
		}
	}
	return last
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type geocodeResult struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Elevation   float64 `json:"elevation"`
	CountryCode string  `json:"country_code"`
	Country     string  `json:"country"`
	Admin1      string  `json:"admin1"`
	Timezone    string  `json:"timezone"`
	Population  int64   `json:"population"`
}

func (r geocodeResult) toLocation() Location {
	return Location{ID: r.ID, Name: r.Name, Latitude: r.Latitude, Longitude: r.Longitude, Elevation: r.Elevation, CountryCode: r.CountryCode, Country: r.Country, Admin1: r.Admin1, Timezone: r.Timezone, Population: r.Population}
}

// Search resolves a place name to zero or more candidate locations —
// geocoding is inherently ambiguous (same name, different country/region),
// so this always returns a list rather than picking one; the caller
// disambiguates and, if it wants current/forecast data, replays the
// chosen result's ID as "location_id".
func (c *openMeteoClient) Search(ctx context.Context, name string, count int, language string) ([]Location, error) {
	q := url.Values{"name": {name}, "count": {strconv.Itoa(count)}, "language": {language}, "format": {"json"}}
	var envelope struct {
		Results []geocodeResult `json:"results"`
	}
	if err := c.getJSON(ctx, c.geocodeURL, "/search", q, &envelope); err != nil {
		return nil, err
	}
	out := make([]Location, 0, len(envelope.Results))
	for _, r := range envelope.Results {
		// Fail closed on malformed provider data rather than surfacing a
		// half-populated location (plan step 4).
		if r.ID <= 0 || strings.TrimSpace(r.Name) == "" || !(r.Latitude >= -90 && r.Latitude <= 90) || !(r.Longitude >= -180 && r.Longitude <= 180) {
			continue
		}
		out = append(out, r.toLocation())
	}
	return out, nil
}

// GetByID resolves a location previously returned by Search back to its
// coordinates, by its Open-Meteo geocoding ID. This is what lets
// current/forecast/air-quality accept "location_id" instead of an
// arbitrary caller-supplied URL (plan step 3 / STOP conditions).
func (c *openMeteoClient) GetByID(ctx context.Context, id int64) (Location, error) {
	q := url.Values{"id": {strconv.FormatInt(id, 10)}}
	var r geocodeResult
	if err := c.getJSON(ctx, c.geocodeURL, "/get", q, &r); err != nil {
		return Location{}, err
	}
	if r.ID != id || strings.TrimSpace(r.Name) == "" || !(r.Latitude >= -90 && r.Latitude <= 90) || !(r.Longitude >= -180 && r.Longitude <= 180) {
		return Location{}, errors.New("open-meteo: malformed geocode result")
	}
	return r.toLocation(), nil
}

func unitQuery(u Units) url.Values {
	return url.Values{
		"temperature_unit":   {u.Temperature},
		"wind_speed_unit":    {u.WindSpeed},
		"precipitation_unit": {u.Precipitation},
		"timezone":           {u.Timezone},
	}
}

type currentEnvelope struct {
	Timezone         string `json:"timezone"`
	UTCOffsetSeconds int    `json:"utc_offset_seconds"`
	Current          struct {
		Time                string   `json:"time"`
		Temperature2m       *float64 `json:"temperature_2m"`
		RelativeHumidity2m  *float64 `json:"relative_humidity_2m"`
		ApparentTemperature *float64 `json:"apparent_temperature"`
		IsDay               *int     `json:"is_day"`
		Precipitation       *float64 `json:"precipitation"`
		WeatherCode         *int     `json:"weather_code"`
		WindSpeed10m        *float64 `json:"wind_speed_10m"`
		WindDirection10m    *float64 `json:"wind_direction_10m"`
	} `json:"current"`
}

// Current fetches Open-Meteo's current-conditions snapshot. It returns the
// resolved IANA timezone name and UTC offset (seconds) alongside the
// conditions, since the caller (service.go) needs both to echo an
// unambiguous timezone back and to build the cache key.
func (c *openMeteoClient) Current(ctx context.Context, lat, lon float64, u Units) (CurrentConditions, string, int, error) {
	q := unitQuery(u)
	q.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	q.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,is_day,precipitation,weather_code,wind_speed_10m,wind_direction_10m")

	var envelope currentEnvelope
	if err := c.getJSON(ctx, c.forecastURL, "/forecast", q, &envelope); err != nil {
		return CurrentConditions{}, "", 0, err
	}
	cur := envelope.Current
	if !validEnvelope(envelope.Timezone, envelope.UTCOffsetSeconds) || cur.Temperature2m == nil || cur.WeatherCode == nil || cur.Time == "" {
		return CurrentConditions{}, "", 0, errors.New("open-meteo: malformed current-conditions response")
	}
	t, err := parseLocalTime(cur.Time, envelope.UTCOffsetSeconds)
	if err != nil {
		return CurrentConditions{}, "", 0, fmt.Errorf("open-meteo: malformed current time: %w", err)
	}
	out := CurrentConditions{
		Time:                t,
		Temperature:         *cur.Temperature2m,
		WeatherCode:         *cur.WeatherCode,
		WeatherText:         weatherText(*cur.WeatherCode),
		ApparentTemperature: deref(cur.ApparentTemperature),
		HumidityPercent:     deref(cur.RelativeHumidity2m),
		Precipitation:       deref(cur.Precipitation),
		WindSpeed:           deref(cur.WindSpeed10m),
		WindDirection:       deref(cur.WindDirection10m),
		IsDay:               cur.IsDay != nil && *cur.IsDay != 0,
	}
	return out, envelope.Timezone, envelope.UTCOffsetSeconds, nil
}

type forecastEnvelope struct {
	Timezone         string `json:"timezone"`
	UTCOffsetSeconds int    `json:"utc_offset_seconds"`
	Hourly           struct {
		Time                     []string   `json:"time"`
		Temperature2m            []*float64 `json:"temperature_2m"`
		PrecipitationProbability []*float64 `json:"precipitation_probability"`
		Precipitation            []*float64 `json:"precipitation"`
		WeatherCode              []*int     `json:"weather_code"`
		RelativeHumidity2m       []*float64 `json:"relative_humidity_2m"`
		WindSpeed10m             []*float64 `json:"wind_speed_10m"`
	} `json:"hourly"`
	Daily struct {
		Time             []string   `json:"time"`
		WeatherCode      []*int     `json:"weather_code"`
		Temperature2mMax []*float64 `json:"temperature_2m_max"`
		Temperature2mMin []*float64 `json:"temperature_2m_min"`
		Sunrise          []string   `json:"sunrise"`
		Sunset           []string   `json:"sunset"`
		PrecipitationSum []*float64 `json:"precipitation_sum"`
	} `json:"daily"`
}

// hourlyFieldParams/dailyFieldParams map our allow-listed field names
// (see service.go's hourlyFieldsAllowed/dailyFieldsAllowed) to the
// Open-Meteo variable name requested in the "hourly"/"daily" query
// parameter. Both happen to be identical to our field names today, kept
// separate so a future rename on either side doesn't have to move in
// lockstep.
func (c *openMeteoClient) Forecast(ctx context.Context, lat, lon float64, u Units, days int, hourly, daily []string) (HourlyForecast, DailyForecast, string, int, error) {
	q := unitQuery(u)
	q.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	q.Set("forecast_days", strconv.Itoa(days))
	if len(hourly) > 0 {
		q.Set("hourly", strings.Join(hourly, ","))
	}
	if len(daily) > 0 {
		q.Set("daily", strings.Join(daily, ","))
	}

	var envelope forecastEnvelope
	if err := c.getJSON(ctx, c.forecastURL, "/forecast", q, &envelope); err != nil {
		return HourlyForecast{}, DailyForecast{}, "", 0, err
	}

	if !validEnvelope(envelope.Timezone, envelope.UTCOffsetSeconds) {
		return HourlyForecast{}, DailyForecast{}, "", 0, errors.New("open-meteo: malformed forecast timezone")
	}
	// Parallel arrays must match time exactly and carry no nulls: a null
	// weather_code is not "clear sky" and a null temperature is not 0
	// (E2-P2-10).
	for _, f := range hourly {
		var bad bool
		switch f {
		case "temperature_2m":
			_, bad = floatSeries(envelope.Hourly.Temperature2m, len(envelope.Hourly.Time))
		case "precipitation_probability":
			_, bad = floatSeries(envelope.Hourly.PrecipitationProbability, len(envelope.Hourly.Time))
		case "precipitation":
			_, bad = floatSeries(envelope.Hourly.Precipitation, len(envelope.Hourly.Time))
		case "weather_code":
			_, bad = intSeries(envelope.Hourly.WeatherCode, len(envelope.Hourly.Time))
		case "relative_humidity_2m":
			_, bad = floatSeries(envelope.Hourly.RelativeHumidity2m, len(envelope.Hourly.Time))
		case "wind_speed_10m":
			_, bad = floatSeries(envelope.Hourly.WindSpeed10m, len(envelope.Hourly.Time))
		}
		if bad {
			return HourlyForecast{}, DailyForecast{}, "", 0, errors.New("open-meteo: malformed hourly series")
		}
	}
	for _, d := range envelope.Daily.Time {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return HourlyForecast{}, DailyForecast{}, "", 0, errors.New("open-meteo: malformed daily date")
		}
	}
	for _, f := range daily {
		var bad bool
		switch f {
		case "weather_code":
			_, bad = intSeries(envelope.Daily.WeatherCode, len(envelope.Daily.Time))
		case "temperature_2m_max":
			_, bad = floatSeries(envelope.Daily.Temperature2mMax, len(envelope.Daily.Time))
		case "temperature_2m_min":
			_, bad = floatSeries(envelope.Daily.Temperature2mMin, len(envelope.Daily.Time))
		case "precipitation_sum":
			_, bad = floatSeries(envelope.Daily.PrecipitationSum, len(envelope.Daily.Time))
		case "sunrise":
			bad = len(envelope.Daily.Sunrise) != len(envelope.Daily.Time)
		case "sunset":
			bad = len(envelope.Daily.Sunset) != len(envelope.Daily.Time)
		}
		if bad {
			return HourlyForecast{}, DailyForecast{}, "", 0, errors.New("open-meteo: malformed daily series")
		}
	}

	var hf HourlyForecast
	if len(hourly) > 0 {
		times, err := parseLocalTimes(envelope.Hourly.Time, envelope.UTCOffsetSeconds)
		if err != nil {
			return HourlyForecast{}, DailyForecast{}, "", 0, fmt.Errorf("open-meteo: malformed hourly time: %w", err)
		}
		hf.Time = times
		for _, f := range hourly {
			switch f {
			case "temperature_2m":
				hf.Temperature, _ = floatSeries(envelope.Hourly.Temperature2m, len(envelope.Hourly.Time))
			case "precipitation_probability":
				hf.PrecipitationProbability, _ = floatSeries(envelope.Hourly.PrecipitationProbability, len(envelope.Hourly.Time))
			case "precipitation":
				hf.Precipitation, _ = floatSeries(envelope.Hourly.Precipitation, len(envelope.Hourly.Time))
			case "weather_code":
				hf.WeatherCode, _ = intSeries(envelope.Hourly.WeatherCode, len(envelope.Hourly.Time))
				hf.WeatherText = weatherTexts(hf.WeatherCode)
			case "relative_humidity_2m":
				hf.RelativeHumidity, _ = floatSeries(envelope.Hourly.RelativeHumidity2m, len(envelope.Hourly.Time))
			case "wind_speed_10m":
				hf.WindSpeed, _ = floatSeries(envelope.Hourly.WindSpeed10m, len(envelope.Hourly.Time))
			}
		}
	}

	var df DailyForecast
	if len(daily) > 0 {
		df.Time = envelope.Daily.Time
		for _, f := range daily {
			switch f {
			case "weather_code":
				df.WeatherCode, _ = intSeries(envelope.Daily.WeatherCode, len(envelope.Daily.Time))
				df.WeatherText = weatherTexts(df.WeatherCode)
			case "temperature_2m_max":
				df.TemperatureMax, _ = floatSeries(envelope.Daily.Temperature2mMax, len(envelope.Daily.Time))
			case "temperature_2m_min":
				df.TemperatureMin, _ = floatSeries(envelope.Daily.Temperature2mMin, len(envelope.Daily.Time))
			case "sunrise":
				sr, err := parseLocalTimes(envelope.Daily.Sunrise, envelope.UTCOffsetSeconds)
				if err != nil {
					return HourlyForecast{}, DailyForecast{}, "", 0, fmt.Errorf("open-meteo: malformed sunrise time: %w", err)
				}
				df.Sunrise = sr
			case "sunset":
				ss, err := parseLocalTimes(envelope.Daily.Sunset, envelope.UTCOffsetSeconds)
				if err != nil {
					return HourlyForecast{}, DailyForecast{}, "", 0, fmt.Errorf("open-meteo: malformed sunset time: %w", err)
				}
				df.Sunset = ss
			case "precipitation_sum":
				df.PrecipitationSum, _ = floatSeries(envelope.Daily.PrecipitationSum, len(envelope.Daily.Time))
			}
		}
	}

	return hf, df, envelope.Timezone, envelope.UTCOffsetSeconds, nil
}

type airQualityEnvelope struct {
	Timezone         string `json:"timezone"`
	UTCOffsetSeconds int    `json:"utc_offset_seconds"`
	Current          struct {
		Time            string   `json:"time"`
		USAQI           *float64 `json:"us_aqi"`
		EuropeanAQI     *float64 `json:"european_aqi"`
		PM2_5           *float64 `json:"pm2_5"`
		PM10            *float64 `json:"pm10"`
		Ozone           *float64 `json:"ozone"`
		CarbonMonoxide  *float64 `json:"carbon_monoxide"`
		NitrogenDioxide *float64 `json:"nitrogen_dioxide"`
		SulphurDioxide  *float64 `json:"sulphur_dioxide"`
	} `json:"current"`
}

func (c *openMeteoClient) AirQuality(ctx context.Context, lat, lon float64, timezone string, fields []string) (AirQuality, string, int, error) {
	q := url.Values{
		"latitude":  {strconv.FormatFloat(lat, 'f', -1, 64)},
		"longitude": {strconv.FormatFloat(lon, 'f', -1, 64)},
		"timezone":  {timezone},
		"current":   {strings.Join(fields, ",")},
	}
	var envelope airQualityEnvelope
	if err := c.getJSON(ctx, c.airQualityURL, "/air-quality", q, &envelope); err != nil {
		return AirQuality{}, "", 0, err
	}
	if !validEnvelope(envelope.Timezone, envelope.UTCOffsetSeconds) || envelope.Current.Time == "" {
		return AirQuality{}, "", 0, errors.New("open-meteo: malformed air-quality response")
	}
	t, err := parseLocalTime(envelope.Current.Time, envelope.UTCOffsetSeconds)
	if err != nil {
		return AirQuality{}, "", 0, fmt.Errorf("open-meteo: malformed air-quality time: %w", err)
	}
	out := AirQuality{
		Time:            t,
		USAQI:           deref(envelope.Current.USAQI),
		EuropeanAQI:     deref(envelope.Current.EuropeanAQI),
		PM2_5:           deref(envelope.Current.PM2_5),
		PM10:            deref(envelope.Current.PM10),
		Ozone:           deref(envelope.Current.Ozone),
		CarbonMonoxide:  deref(envelope.Current.CarbonMonoxide),
		NitrogenDioxide: deref(envelope.Current.NitrogenDioxide),
		SulphurDioxide:  deref(envelope.Current.SulphurDioxide),
	}
	return out, envelope.Timezone, envelope.UTCOffsetSeconds, nil
}

func validEnvelope(timezone string, offset int) bool {
	return strings.TrimSpace(timezone) != "" && offset >= -43200 && offset <= 50400
}

func deref(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func weatherTexts(codes []int) []string {
	if codes == nil {
		return nil
	}
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = weatherText(c)
	}
	return out
}

// parseLocalTime parses an Open-Meteo naive local timestamp
// ("2006-01-02T15:04") using the numeric UTC offset the same response
// carries, so the resulting time.Time is an unambiguous instant regardless
// of which "timezone" the request asked for (including "auto").
func parseLocalTime(s string, offsetSeconds int) (time.Time, error) {
	loc := time.FixedZone("", offsetSeconds)
	if t, err := time.ParseInLocation("2006-01-02T15:04", s, loc); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02T15:04:05", s, loc)
}

func parseLocalTimes(values []string, offsetSeconds int) ([]time.Time, error) {
	out := make([]time.Time, len(values))
	for i, v := range values {
		t, err := parseLocalTime(v, offsetSeconds)
		if err != nil {
			return nil, err
		}
		out[i] = t
	}
	return out, nil
}

func floatSeries(in []*float64, want int) ([]float64, bool) {
	if len(in) != want {
		return nil, true
	}
	out := make([]float64, len(in))
	for i, v := range in {
		if v == nil {
			return nil, true
		}
		out[i] = *v
	}
	return out, false
}

func intSeries(in []*int, want int) ([]int, bool) {
	if len(in) != want {
		return nil, true
	}
	out := make([]int, len(in))
	for i, v := range in {
		if v == nil {
			return nil, true
		}
		out[i] = *v
	}
	return out, false
}
