package weather

import "time"

// disclaimer is attached to every current/forecast/air-quality response.
// This service reports Open-Meteo's model output, not certified
// observations, and must never be relied on for emergency decisions (see
// plans/011-weather-service.md's STOP conditions and "Why this matters").
const disclaimer = "Forecast data from Open-Meteo (open-meteo.com); not a certified source and not suitable for emergency, aviation, or marine safety decisions."

// Location is one geocoding result: a place name resolved to coordinates
// plus enough metadata (country, admin area, timezone) to disambiguate it
// from same-named places elsewhere. ID is Open-Meteo's own geocoding ID —
// it can be replayed into a later current/forecast/air-quality call via
// "location_id" instead of restating lat/lon.
type Location struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Elevation   float64 `json:"elevation,omitempty"`
	CountryCode string  `json:"country_code,omitempty"`
	Country     string  `json:"country,omitempty"`
	Admin1      string  `json:"admin1,omitempty"`
	Timezone    string  `json:"timezone,omitempty"`
	Population  int64   `json:"population,omitempty"`
}

// Units captures the explicit unit choice a response was rendered in — it
// always echoes back what was actually used (after defaulting), never left
// implicit, so callers never have to guess whether a number is °C or °F.
type Units struct {
	Temperature   string `json:"temperature"`   // celsius | fahrenheit
	WindSpeed     string `json:"wind_speed"`    // kmh | mph | ms | kn
	Precipitation string `json:"precipitation"` // mm | inch
	Timezone      string `json:"timezone"`      // IANA name or "auto"
}

// CurrentConditions is Open-Meteo's current-weather snapshot, normalized
// to named fields. WeatherCode is the raw WMO code; WeatherText is our
// best-effort human label for it — see weatherCodeText, which never drops
// the raw code even for a code it doesn't recognize.
type CurrentConditions struct {
	Time                time.Time `json:"time"`
	Temperature         float64   `json:"temperature"`
	ApparentTemperature float64   `json:"apparent_temperature"`
	HumidityPercent     float64   `json:"humidity_percent"`
	IsDay               bool      `json:"is_day"`
	Precipitation       float64   `json:"precipitation"`
	WeatherCode         int       `json:"weather_code"`
	WeatherText         string    `json:"weather_text"`
	WindSpeed           float64   `json:"wind_speed"`
	WindDirection       float64   `json:"wind_direction"`
}

// HourlyForecast mirrors Open-Meteo's own shape: parallel arrays indexed by
// Time. Only the fields actually requested (see forecastRequest.Hourly)
// are populated; the rest stay nil and are omitted from the JSON.
type HourlyForecast struct {
	Time                     []time.Time `json:"time"`
	Temperature              []float64   `json:"temperature,omitempty"`
	PrecipitationProbability []float64   `json:"precipitation_probability,omitempty"`
	Precipitation            []float64   `json:"precipitation,omitempty"`
	WeatherCode              []int       `json:"weather_code,omitempty"`
	WeatherText              []string    `json:"weather_text,omitempty"`
	RelativeHumidity         []float64   `json:"relative_humidity,omitempty"`
	WindSpeed                []float64   `json:"wind_speed,omitempty"`
}

// DailyForecast is the daily-resolution counterpart of HourlyForecast; Time
// holds calendar dates (no time-of-day), Sunrise/Sunset are full instants.
type DailyForecast struct {
	Time             []string    `json:"time"`
	WeatherCode      []int       `json:"weather_code,omitempty"`
	WeatherText      []string    `json:"weather_text,omitempty"`
	TemperatureMax   []float64   `json:"temperature_max,omitempty"`
	TemperatureMin   []float64   `json:"temperature_min,omitempty"`
	Sunrise          []time.Time `json:"sunrise,omitempty"`
	Sunset           []time.Time `json:"sunset,omitempty"`
	PrecipitationSum []float64   `json:"precipitation_sum,omitempty"`
}

// AirQuality is the optional Open-Meteo Air Quality adapter's current
// snapshot — disabled by default (WEATHER_ENABLE_AIR_QUALITY).
type AirQuality struct {
	Time            time.Time `json:"time"`
	USAQI           float64   `json:"us_aqi,omitempty"`
	EuropeanAQI     float64   `json:"european_aqi,omitempty"`
	PM2_5           float64   `json:"pm2_5,omitempty"`
	PM10            float64   `json:"pm10,omitempty"`
	Ozone           float64   `json:"ozone,omitempty"`
	CarbonMonoxide  float64   `json:"carbon_monoxide,omitempty"`
	NitrogenDioxide float64   `json:"nitrogen_dioxide,omitempty"`
	SulphurDioxide  float64   `json:"sulphur_dioxide,omitempty"`
}

// weatherCodeText maps WMO weather-interpretation codes (the "ww" table
// Open-Meteo documents) to a short human label. Per the plan's maintenance
// notes, an unrecognized code must not be dropped — callers always get the
// raw numeric code alongside this best-effort text.
var weatherCodeText = map[int]string{
	0:  "clear sky",
	1:  "mainly clear",
	2:  "partly cloudy",
	3:  "overcast",
	45: "fog",
	48: "depositing rime fog",
	51: "light drizzle",
	53: "moderate drizzle",
	55: "dense drizzle",
	56: "light freezing drizzle",
	57: "dense freezing drizzle",
	61: "slight rain",
	63: "moderate rain",
	65: "heavy rain",
	66: "light freezing rain",
	67: "heavy freezing rain",
	71: "slight snow fall",
	73: "moderate snow fall",
	75: "heavy snow fall",
	77: "snow grains",
	80: "slight rain showers",
	81: "moderate rain showers",
	82: "violent rain showers",
	85: "slight snow showers",
	86: "heavy snow showers",
	95: "thunderstorm",
	96: "thunderstorm with slight hail",
	99: "thunderstorm with heavy hail",
}

func weatherText(code int) string {
	if text, ok := weatherCodeText[code]; ok {
		return text
	}
	return "unknown weather code"
}
