package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Données des widgets ouverts en grand : les dernières minutes en courbes, et
// la météo des jours suivants.

// pastValues garde les derniers relevés demandés par les widgets (rien n'est
// mesuré quand aucun widget ne regarde).
type pastValues struct {
	mu   sync.Mutex
	rows []pastRow
}

type pastRow struct {
	At int64     `json:"at"`
	V  []float64 `json:"v"`
}

const pastKeep = 10 * time.Minute

var perfPast, netPast pastValues

func (p *pastValues) add(v ...float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UnixMilli()
	if n := len(p.rows); n > 0 && now-p.rows[n-1].At < 900 { // plusieurs pages ouvertes : un relevé par seconde suffit
		return
	}
	for i := range v {
		v[i] = math.Round(v[i])
	}
	p.rows = append(p.rows, pastRow{now, v})
	for len(p.rows) > 0 && now-p.rows[0].At > pastKeep.Milliseconds() {
		p.rows = p.rows[1:]
	}
}

func (p *pastValues) list() []pastRow {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]pastRow{}, p.rows...)
}

// AppLoad : ce qu'une appli demande au PC (tous ses processus réunis).
type AppLoad struct {
	Name string  `json:"name"`
	CPU  float64 `json:"cpu"` // % du processeur entier
	MB   int     `json:"mb"`
}

// ---------------------------------------------------------------- météo

type forecastHour struct {
	Time string  `json:"time"` // heure locale de la ville, « 2026-12-22T15:00 »
	Temp float64 `json:"temp"`
	Rain float64 `json:"rain"`
	Code int     `json:"code"`
}

type forecastDay struct {
	Date    string  `json:"date"`
	Code    int     `json:"code"`
	Cond    string  `json:"cond"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Rain    float64 `json:"rain"`
	Sunrise string  `json:"sunrise"`
	Sunset  string  `json:"sunset"`
}

type forecast struct {
	WeatherInfo
	Feels    float64        `json:"feels"`
	Humidity float64        `json:"humidity"`
	Time     string         `json:"time"`
	Hours    []forecastHour `json:"hours"`
	Days     []forecastDay  `json:"days"`
}

var forecasts = struct {
	sync.Mutex
	m map[string]forecast
	t map[string]time.Time
}{m: map[string]forecast{}, t: map[string]time.Time{}}

func cachedForecast(city string) (forecast, error) {
	key := strings.ToLower(strings.TrimSpace(city))
	forecasts.Lock()
	f, at := forecasts.m[key], forecasts.t[key]
	forecasts.Unlock()
	if time.Since(at) < 15*time.Minute {
		return f, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	f, err := forecastData(ctx, city)
	if err != nil {
		return f, err
	}
	forecasts.Lock()
	forecasts.m[key], forecasts.t[key] = f, time.Now()
	forecasts.Unlock()
	return f, nil
}

func forecastData(ctx context.Context, city string) (forecast, error) {
	name, lat, lon, err := geocode(ctx, city)
	if err != nil {
		return forecast{}, err
	}
	var w struct {
		Current struct {
			Time  string  `json:"time"`
			Temp  float64 `json:"temperature_2m"`
			Feels float64 `json:"apparent_temperature"`
			Hum   float64 `json:"relative_humidity_2m"`
			Code  int     `json:"weather_code"`
			Wind  float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Hourly struct {
			Time []string  `json:"time"`
			Temp []float64 `json:"temperature_2m"`
			Rain []float64 `json:"precipitation_probability"`
			Code []int     `json:"weather_code"`
		} `json:"hourly"`
		Daily struct {
			Time    []string  `json:"time"`
			Code    []int     `json:"weather_code"`
			Max     []float64 `json:"temperature_2m_max"`
			Min     []float64 `json:"temperature_2m_min"`
			Rain    []float64 `json:"precipitation_probability_max"`
			Sunrise []string  `json:"sunrise"`
			Sunset  []string  `json:"sunset"`
		} `json:"daily"`
	}
	u := fmt.Sprintf("%s/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,apparent_temperature,relative_humidity_2m,weather_code,wind_speed_10m"+
		"&hourly=temperature_2m,precipitation_probability,weather_code&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,sunrise,sunset&timezone=auto&forecast_days=7",
		weatherBase, lat, lon)
	if err := getJSON(ctx, u, &w); err != nil {
		return forecast{}, err
	}
	c := w.Current
	f := forecast{Feels: c.Feels, Humidity: c.Hum, Time: c.Time, Hours: []forecastHour{}, Days: []forecastDay{},
		WeatherInfo: WeatherInfo{City: name, Temp: c.Temp, Code: c.Code, Cond: T(weatherCodes[c.Code]), Wind: c.Wind}}
	h, d := w.Hourly, w.Daily
	for i := range min(len(h.Time), len(h.Temp), len(h.Rain), len(h.Code)) {
		if len(c.Time) >= 13 && h.Time[i][:min(13, len(h.Time[i]))] >= c.Time[:13] && len(f.Hours) < 24 {
			f.Hours = append(f.Hours, forecastHour{h.Time[i], h.Temp[i], h.Rain[i], h.Code[i]})
		}
	}
	for i := range min(len(d.Time), len(d.Code), len(d.Max), len(d.Min), len(d.Rain), len(d.Sunrise), len(d.Sunset)) {
		f.Days = append(f.Days, forecastDay{d.Time[i], d.Code[i], T(weatherCodes[d.Code[i]]), d.Min[i], d.Max[i], d.Rain[i], d.Sunrise[i], d.Sunset[i]})
	}
	if len(f.Days) > 0 {
		f.Min, f.Max, f.Rain = f.Days[0].Min, f.Days[0].Max, f.Days[0].Rain
	}
	return f, nil
}
