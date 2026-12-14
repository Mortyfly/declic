package main

import (
	"net/http/httptest"
	"testing"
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
