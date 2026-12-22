//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPhonePad(t *testing.T) {
	app, p := setup(t)
	mux := http.NewServeMux()
	(&Bridge{app: app}).padRoutes(mux)
	send := func(body string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/pointer", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
		return w.Code
	}
	p.Events = nil
	if c := send(`{"dx":5}`); c != 403 || len(p.Events) != 0 {
		t.Fatalf("pavé non autorisé : %d %v", c, p.Events)
	}
	_ = app.store.UpdateConfig(func(c *Config) { c.PhonePad = true })
	if c := send(`{"dx":5,"dy":-3}`); c != 204 || !strings.Contains(strings.Join(p.Events, " "), "pavé 5,-3") {
		t.Errorf("%d %v", c, p.Events)
	}
	for _, bad := range []string{`{"key":"win+r"}`, `{"op":"rm"}`} {
		if c := send(bad); c != 400 {
			t.Errorf("%s accepté (%d)", bad, c)
		}
	}
	_ = send(`{"op":"down"}`)
	if padHeld.t == nil {
		t.Error("bouton tenu sans garde-fou")
	}
	_ = send(`{"op":"up"}`)
	if padHeld.t != nil {
		t.Error("garde-fou encore armé")
	}
}

func TestGameBoard(t *testing.T) {
	_, p := setup(t)
	gameSeen.last = FullscreenInfo{}
	p.Full = FullscreenInfo{Process: "chrome.exe", Title: "Vidéo"}
	if g := gameNow(); g.Name != "" {
		t.Errorf("un navigateur n'est pas un jeu : %+v", g)
	}
	p.Full = FullscreenInfo{Process: "jeu.exe", Title: "Mon jeu", Since: 5}
	if g := gameNow(); g.Name != "Mon jeu" || !g.Front || g.Since != 5 {
		t.Errorf("%+v", g)
	}
	p.Full = FullscreenInfo{}
	if g := gameNow(); g.Name != "" {
		t.Errorf("jeu fermé encore affiché : %+v", g)
	}
}
