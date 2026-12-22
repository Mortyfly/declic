package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDirectAnswers(t *testing.T) {
	for q, want := range map[string]string{
		"3 h + 45 min":        "3 h 45 min",
		"1h30 * 3":            "4 h 30 min",
		"2 h - 45 min":        "1 h 15 min",
		"1h15 + 0h50":         "2 h 5 min",
		"3 h / 45 min":        "4",
		"15 % de 80":          "12",
		"20% of 50":           "10",
		"2 h 15 min + 10 min": "2 h 25 min",
	} {
		if it := answerItem(q); it == nil || it.Title != want {
			t.Errorf("%q : %+v, attendu %q", q, it, want)
		}
	}
	for _, q := range []string{"3 heroes + 2", "chrome", "12", "2026", "1h30", "45 zorglub", "90 km/h"} {
		if it := answerItem(q); it != nil {
			t.Errorf("%q ne doit rien donner : %+v", q, it)
		}
	}
	if it := answerItem("dans 45 jours"); it == nil || !strings.HasSuffix(it.Title, time.Now().AddDate(0, 0, 45).Format("02/01/2006")) {
		t.Errorf("date : %+v", it)
	}
}

func TestCurrencies(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"base":"EUR","date":"2026-12-18","rates":{"USD":1.25,"GBP":0.8}}`))
	}))
	defer srv.Close()
	oldURL, old := ratesURL, rates
	ratesURL, rates = srv.URL, &rateTable{}
	defer func() { ratesURL, rates = oldURL, old }()
	for q, want := range map[string]string{"45 usd": "36", "$100": "80", "100 € en £": "80", "10 eur": "12,5"} {
		it := answerItem(q)
		if it == nil || !strings.HasPrefix(it.Title, want) {
			t.Errorf("%q : %+v, attendu %q", q, it, want)
		}
	}
	if calls != 1 {
		t.Errorf("les taux doivent servir plusieurs fois : %d demandes", calls)
	}
	// Une ancienne table reste utilisable si le service ne répond plus.
	srv.Close()
	rates.at = time.Now().Add(-48 * time.Hour)
	if it := answerItem("45 usd"); it == nil {
		t.Error("taux connus perdus sans Internet")
	}
}

func TestTimerQueries(t *testing.T) {
	for q, want := range map[string]timerAsk{
		"minuteur 12 pâtes":         {seconds: 720, label: "pâtes"},
		"Minuteur 1h30":             {seconds: 5400},
		"timer 45 s":                {seconds: 45},
		"rappel 18h30 appeler Paul": {at: "18:30", label: "appeler Paul"},
		"rappel dans 20 min four":   {seconds: 1200, label: "four"},
	} {
		if got, ok := parseTimer(q); !ok || got != want {
			t.Errorf("%q : %+v %v", q, got, ok)
		}
	}
	for _, q := range []string{"minuteur", "minuteur pâtes", "rappel 27h80", "minuteur 0"} {
		if got, ok := parseTimer(q); ok {
			t.Errorf("%q accepté : %+v", q, got)
		}
	}
}
