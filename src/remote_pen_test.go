//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPen(t *testing.T) {
	app, p := setup(t)
	mux := http.NewServeMux()
	(&Bridge{app: app}).penRoutes(mux)
	send := func(body string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/pen", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
		return w.Code
	}
	events := func() string {
		p.mu.Lock()
		defer p.mu.Unlock()
		return strings.Join(p.Events, "\n")
	}
	if c := send(`{"pts":[[0.5,0.5,0.5,0,0,1,0]]}`); c != 403 {
		t.Fatal("stylet non autorisé :", c)
	}
	_ = app.store.UpdateConfig(func(c *Config) { c.PhonePad = true })
	for _, bad := range []string{`{"pts":[]}`, `{"pts":[[0,0,0,0,0,7,0]]}`, `{"pts":"x"}`} {
		if c := send(bad); c != 400 {
			t.Errorf("%s accepté (%d)", bad, c)
		}
	}
	p.mu.Lock()
	p.Events = nil
	p.mu.Unlock()
	if c := send(`{"zone":"window","pts":[[0,0,0.5,0,0,1,0],[0.5,2,1,0,0,1,0],[1,1,0,0,0,2,0]]}`); c != 204 {
		t.Fatal(c)
	}
	time.Sleep(60 * time.Millisecond)
	want := []string{
		"stylet 100,100 pression 0 près true posé false", // il s'approche
		"stylet 100,100 pression 512 près true posé true",
		"stylet 500,700 pression 1024 près true posé true",
		"stylet 500,700 pression 0 près true posé false", // il se lève où il était
		"stylet 500,700 pression 0 près false posé false",
	}
	if got := events(); got != strings.Join(want, "\n") {
		t.Errorf("reçu :\n%s", got)
	}
	// Réseau coupé en plein trait : le stylet reste tenu, puis se lève seul.
	_ = send(`{"pts":[[0.5,0.5,0.5,0,0,1,0]]}`)
	time.Sleep(200 * time.Millisecond)
	if n := strings.Count(events(), "960,540 pression 512"); n < 2 {
		t.Error("le trait n'est pas entretenu :", n)
	}
	time.Sleep(penSilent)
	if !strings.HasSuffix(events(), "près false posé false") {
		t.Error("le trait est resté posé :", events())
	}
}
