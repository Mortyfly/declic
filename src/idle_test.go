package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestPollingRequest(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/media", true},
		{"GET", "/api/media/art", true},
		{"GET", "/api/pwidget?id=discord.voix", true},
		{"POST", "/api/media/next", false}, // un clic : activité
		{"POST", "/api/pwidget", false},
		{"GET", "/api/state", false},
		{"GET", "/palette", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := pollingRequest(r); got != c.want {
			t.Errorf("%s %s : %v, attendu %v", c.method, c.path, got, c.want)
		}
	}
}

func TestIdleTrimDue(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	last := t0.UnixMilli()
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	cases := []struct {
		name               string
		now                time.Time
		trimmedFor         int64
		trimmedAt          time.Time
		wantDue, wantFirst bool
	}{
		{"encore actif", at(3 * time.Minute), 0, time.Time{}, false, false},
		{"début du repos", at(5 * time.Minute), 0, time.Time{}, true, true},
		{"déjà rendu il y a peu", at(20 * time.Minute), last, at(5 * time.Minute), false, false},
		{"toujours au repos 30 min après", at(36 * time.Minute), last, at(5 * time.Minute), true, false},
	}
	for _, c := range cases {
		due, first := idleTrimDue(c.now, last, c.trimmedFor, c.trimmedAt)
		if due != c.wantDue || first != c.wantFirst {
			t.Errorf("%s : (%v, %v), attendu (%v, %v)", c.name, due, first, c.wantDue, c.wantFirst)
		}
	}
}
