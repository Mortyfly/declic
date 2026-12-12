//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageFollowsActiveApp(t *testing.T) {
	app, p := setup(t)
	_ = app.store.Put(&Shortcut{ID: "k1", Name: "k1", Remote: true, Actions: []Action{{Type: "notify", Params: map[string]string{"message": "x"}}}})
	c := app.store.Config()
	c.LauncherPages = []LauncherPage{
		{ID: "p1", Name: "Accueil", Items: []string{"k1"}},
		{ID: "p2", Name: "Stream", Items: []string{"k1"}, Apps: " OBS64.exe ; C:\\Jeux\\Valorant.exe,, obs64 "},
	}
	c.LauncherPages = cleanPages(c.LauncherPages, func(id string) bool { return id == "k1" })
	_ = app.store.SetConfig(c)
	if got := app.store.Config().LauncherPages[1].Apps; got != "obs64, valorant" {
		t.Fatalf("applis nettoyées : %q", got)
	}
	h := app.bridge.routes()
	tok := app.store.Config().Token
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "192.168.1.42:5555"
		req.Header.Set("X-Token", tok)
		req.Header.Set("X-Declic-Device", "telephone0001")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("%s %s : %d %s", method, path, rr.Code, rr.Body)
		}
		return rr
	}
	var pages []struct{ ID, Apps string }
	_ = json.Unmarshal(do("GET", "/api/pages", "").Body.Bytes(), &pages)
	if len(pages) != 2 || pages[1].Apps != "obs64, valorant" || pages[0].Apps != "" {
		t.Fatalf("pages : %+v", pages)
	}
	// Lier depuis le téléphone : commun à tous les appareils, sans toucher au reste.
	do("POST", "/api/pages/p1/settings", `{"apps":"Photoshop.exe"}`)
	if got := app.store.Config().LauncherPages[0]; got.Apps != "photoshop" || got.Name != "Accueil" {
		t.Fatalf("après liaison : %+v", got)
	}
	do("POST", "/api/pages/p1/settings", `{"apps":""}`)
	if got := app.store.Config().LauncherPages[0].Apps; got != "" {
		t.Fatalf("lien non retiré : %q", got)
	}
	// Appli au premier plan, sans « .exe ».
	p.mu.Lock()
	p.Active = "OBS64.exe"
	p.mu.Unlock()
	activeApp.mu.Lock()
	activeApp.at = activeApp.at.AddDate(-1, 0, 0)
	activeApp.mu.Unlock()
	var act struct {
		App     string
		Running []string
	}
	_ = json.Unmarshal(do("GET", "/api/active", "").Body.Bytes(), &act)
	if act.App != "obs64" || len(act.Running) != 0 {
		t.Fatalf("appli active : %+v", act)
	}
	// Mode « tant que l'appli est ouverte » : les applis liées qui tournent.
	do("POST", "/api/pages/p2/settings", `{"appsMode":"open"}`)
	if m := app.store.Config().LauncherPages[1].AppsMode; m != "open" {
		t.Fatalf("mode : %q", m)
	}
	p.mu.Lock()
	p.Procs = map[string]bool{"obs64.exe": true, "chrome.exe": true}
	p.mu.Unlock()
	_ = json.Unmarshal(do("GET", "/api/active", "").Body.Bytes(), &act)
	if strings.Join(act.Running, ",") != "obs64" {
		t.Fatalf("applis ouvertes : %+v", act.Running)
	}
	var pages2 []struct{ ID, Apps, AppsMode string }
	_ = json.Unmarshal(do("GET", "/api/pages", "").Body.Bytes(), &pages2)
	if pages2[1].AppsMode != "open" {
		t.Fatalf("mode non transmis : %+v", pages2)
	}
	// Sans applis liées, le mode disparaît.
	do("POST", "/api/pages/p2/settings", `{"apps":""}`)
	if m := app.store.Config().LauncherPages[1].AppsMode; m != "" {
		t.Fatalf("mode orphelin : %q", m)
	}
}
