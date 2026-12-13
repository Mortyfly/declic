//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestThemes(t *testing.T) {
	app, p := setup(t)
	themes = &themeStore{dir: t.TempDir()}
	b := builtinThemes()
	if len(b) < 6 {
		t.Fatalf("thèmes fournis : %d", len(b))
	}
	for _, th := range b {
		if !th.Builtin || th.Name == "" {
			t.Fatalf("thème fourni %+v", th)
		}
	}
	// Rien d'autre que des couleurs : pas d'injection de CSS ni d'adresse.
	for _, bad := range []string{
		`{"id":"x1","name":"X","colors":{"accent":"red;}body{background:url(http://evil)"}}`,
		`{"id":"x1","name":"X","colors":{"accent":"url(http://e)"}}`,
		`{"id":"x1","name":"X","font":"Arial\"}*{x:y"}`,
		`{"id":"X Y","name":"X"}`,
		`{"id":"x1","name":""}`,
		`{"id":"x1","name":"X","effect":"fire"}`,
		`{"id":"x1","name":"X","base":"sepia"}`,
	} {
		if _, err := parseTheme([]byte(bad)); err == nil {
			t.Fatalf("thème accepté : %s", bad)
		}
	}
	th, err := parseTheme([]byte(`{"id":"ok-1","name":"Ok","base":"dark","colors":{"accent":"#F80","background":"#101010"},"effect":"acrylic","opacity":5,"radius":99,"builtin":true}`))
	if err != nil || th.Colors.Accent != "#ff8800" || th.Opacity != 1 || *th.Radius != 20 || th.Builtin {
		t.Fatalf("normalisation : %+v %v", th, err)
	}
	css := themeCSS(th, "app", false)
	if !strings.Contains(css, "--accent:#ff8800") || !strings.Contains(css, "--accent-ink:#000000") || !strings.Contains(css, "--bg:#101010") || strings.Contains(css, "transparent") {
		t.Fatalf("css opaque : %s", css)
	}
	th.Opacity = 0.5
	if css := themeCSS(th, "app", true); !strings.Contains(css, "color-mix(in srgb, #101010 50%, transparent)") {
		t.Fatalf("css transparent : %s", css)
	}
	if css := themeCSS(th, "launcher", false); !strings.Contains(css, "--accent:#ff8800") {
		t.Fatalf("css lanceur : %s", css)
	}
	// Enregistrer, choisir, supprimer.
	if _, err := themes.Save([]byte(`{"id":"verre","name":"Copie"}`)); err == nil {
		t.Fatal("thème fourni remplacé")
	}
	if _, err := themes.Save([]byte(`{"id":"mon-theme","name":"Le mien","colors":{"accent":"#123456"}}`)); err != nil {
		t.Fatal(err)
	}
	mux, api := http.NewServeMux(), http.NewServeMux()
	app.themeRoutes(mux, api)
	api.HandleFunc("PUT /api/config", app.hConfig)
	do := func(m *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		m.ServeHTTP(rr, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rr
	}
	if rr := do(api, "PUT", "/api/config", `{"theme":"mon-theme","launcherTheme":"inconnu"}`); rr.Code != 200 {
		t.Fatal(rr.Body.String())
	}
	c := app.store.Config()
	if c.Theme != "mon-theme" || c.LauncherTheme != "" {
		t.Fatalf("config : %q %q", c.Theme, c.LauncherTheme)
	}
	if !strings.Contains(strings.Join(p.Events, "\n"), "palette fermée") {
		t.Fatal("mini-lanceur non recréé")
	}
	if h := app.themeHead("app"); !strings.Contains(h, "--accent:#123456") || !strings.Contains(h, `id="declic-theme"`) {
		t.Fatalf("head : %s", h)
	}
	if rr := do(mux, "GET", "/theme/window?for=launcher", ""); !strings.Contains(rr.Body.String(), `"bg":"#f3f3f3"`) {
		t.Fatalf("fenêtre : %s", rr.Body.String())
	}
	if rr := do(api, "POST", "/api/themes/css", `{"target":"app","theme":{"id":"pv","name":"Pv","base":"dark","colors":{"text":"#eeeeee"}}}`); !strings.Contains(rr.Body.String(), `"scheme":"dark"`) || !strings.Contains(rr.Body.String(), "--ink:#eeeeee") {
		t.Fatalf("aperçu : %s", rr.Body.String())
	}
	if rr := do(api, "DELETE", "/api/themes/mon-theme", ""); rr.Code != 200 || app.store.Config().Theme != "" {
		t.Fatalf("suppression : %d %q", rr.Code, app.store.Config().Theme)
	}
	if rr := do(api, "DELETE", "/api/themes/verre", ""); rr.Code == 200 {
		t.Fatal("thème fourni supprimé")
	}
}
