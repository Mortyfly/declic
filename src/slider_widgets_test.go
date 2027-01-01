package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// quietPlat : un export de test ne va pas dans le vrai dossier Téléchargements.
type quietPlat struct {
	Platform
	dir string
}

func (q quietPlat) KnownFolder(string) string { return q.dir }
func (q quietPlat) Reveal(string)             {}

// Une fausse appli à curseurs : elle retient ce qu'on lui envoie.
type mixApp struct {
	mu   sync.Mutex
	got  []string
	vals string
	srv  *httptest.Server
}

func (m *mixApp) set(vals string) { m.mu.Lock(); m.vals = vals; m.mu.Unlock() }
func (m *mixApp) last() (string, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.got) == 0 {
		return "", 0
	}
	return m.got[len(m.got)-1], len(m.got)
}

const mixManifest = `{"id":"mix-test","name":"Mix","version":"1.0","settings":[],
 "http":{"base":"BASE","every":1},
 "actions":[
  {"id":"vol","name":"Volume","fields":[{"key":"c","label":"c","kind":"text"},{"key":"v","label":"v","kind":"text"}],"request":{"path":"/vol?c={{c}}&v={{v}}"}},
  {"id":"cut","name":"Muet","fields":[{"key":"c","label":"c","kind":"text"}],"request":{"path":"/cut?c={{c}}"}}],
 "states":[
  {"id":"jeu","name":"Jeu","kind":"text","poll":{"path":"/s","value":"jeu"}},
  {"id":"db","name":"dB","kind":"text","poll":{"path":"/s","value":"db"}},
  {"id":"txt","name":"Texte","kind":"text","poll":{"path":"/s","value":"txt"}},
  {"id":"cpu","name":"CPU","kind":"text","poll":{"path":"/s","value":"cpu"}},
  {"id":"on","name":"Coupé","kind":"bool","poll":{"path":"/s","value":"on"}},
  {"id":"onde","name":"Onde","kind":"text","poll":{"path":"/s","value":"onde"}}],
 "widgets":[
  {"id":"all","name":"Tout","kind":"stats","values":[
   {"label":"Jeu","state":"jeu","max":100,"slider":{"action":"vol","param":"v","params":{"c":"jeu"}},"mute":{"action":"cut","params":{"c":"jeu"},"state":"on"},"live":"onde"},
   {"label":"Voix","state":"txt","level":"db","unit":"dB","slider":{"action":"vol","param":"v","params":{"c":"voix"},"min":-60,"max":12,"step":0.1}},
   {"label":"CPU","state":"cpu","max":100}]},
  {"id":"btn","name":"Boutons","kind":"buttons","buttons":[{"label":"A","action":"cut","params":{"c":"a"}}]}]}`

const mixVals = `{"jeu":"40","db":"-12.5","txt":"-12,5 dB","cpu":"7","on":"true","onde":"▂▃"}`

func newMix(t *testing.T) (*App, *mixApp, *http.ServeMux) {
	t.Helper()
	app := shareApp(t)
	m := &mixApp{vals: mixVals}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if r.URL.Path != "/s" {
			m.got = append(m.got, r.URL.Path+" "+r.URL.Query().Get("c")+" "+r.URL.Query().Get("v"))
		}
		_, _ = w.Write([]byte(m.vals))
	}))
	t.Cleanup(m.srv.Close)
	if _, err := installPlugin([]byte(strings.Replace(mixManifest, "BASE", m.srv.URL, 1))); err != nil {
		t.Fatal(err)
	}
	on := true
	if err := plugins.Configure("mix-test", &on, nil, nil); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	widgetRoutes2(mux)
	return app, m, mux
}

func ask(mux *http.ServeMux, method, path, body string) (int, map[string]any) {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// mixValue attend qu'une mesure du widget réponde à ce que dit ok.
func mixValue(t *testing.T, mux *http.ServeMux, i int, what string, ok func(v map[string]any) bool) {
	t.Helper()
	var v map[string]any
	for range 80 {
		_, out := ask(mux, "GET", "/api/pwidget?id=mix-test.all", "")
		if l, _ := out["values"].([]any); len(l) == 3 {
			if v = l[i].(map[string]any); ok(v) {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s : %v", what, v)
}

func sliderPos(v map[string]any) any { s, _ := v["slider"].(map[string]any); return s["pos"] }

func TestSliderRead(t *testing.T) {
	_, m, mux := newMix(t)
	mixValue(t, mux, 0, "curseur simple", func(v map[string]any) bool {
		s, _ := v["slider"].(map[string]any)
		mu, _ := v["mute"].(map[string]any)
		return s["pos"] == 40.0 && s["min"] == 0.0 && s["max"] == 100.0 && s["step"] == 1.0 && mu["on"] == true && mu["off"] == false && v["live"] == "▂▃"
	})
	mixValue(t, mux, 1, "position prise dans level", func(v map[string]any) bool {
		s := v["slider"].(map[string]any)
		return s["pos"] == -12.5 && s["min"] == -60.0 && s["step"] == 0.1 && v["value"] == "-12,5 dB" && v["mute"] == nil && v["live"] == nil
	})
	mixValue(t, mux, 2, "mesure simple", func(v map[string]any) bool { return v["slider"] == nil && v["mute"] == nil && v["pct"] == 7.0 })
	// Une valeur illisible n'est pas 0.
	m.set(`{"jeu":"fermé","db":"0","txt":"0","cpu":"7","on":"false","onde":""}`)
	mixValue(t, mux, 0, "illisible", func(v map[string]any) bool { return v["slider"] != nil && sliderPos(v) == nil })
	mixValue(t, mux, 1, "un vrai zéro", func(v map[string]any) bool { return sliderPos(v) == 0.0 })
	// Appli fermée : curseurs et boutons inactifs.
	m.srv.Close()
	mixValue(t, mux, 1, "appli fermée", func(v map[string]any) bool { return sliderPos(v) == nil })
	mixValue(t, mux, 0, "muet inactif", func(v map[string]any) bool { return v["mute"].(map[string]any)["off"] == true })
}

func TestSliderSend(t *testing.T) {
	_, m, mux := newMix(t)
	mixValue(t, mux, 0, "prêt", func(v map[string]any) bool { return sliderPos(v) != nil })
	for _, c := range []struct{ body, want string }{
		{`"slider":0,"value":55`, "/vol jeu 55"},
		{`"slider":0,"value":55.4`, "/vol jeu 55"},
		{`"slider":0,"value":900`, "/vol jeu 100"},
		{`"slider":0,"value":-3`, "/vol jeu 0"},
		{`"slider":1,"value":-12.34`, "/vol voix -12.3"},
		{`"slider":1,"value":-59.7`, "/vol voix -59.7"},
		{`"slider":1,"value":-0.04`, "/vol voix 0"},
		{`"slider":1,"value":0.30000000000000004`, "/vol voix 0.3"},
		{`"slider":1,"value":99`, "/vol voix 12"},
		{`"mute":0`, "/cut jeu "},
	} {
		if code, out := ask(mux, "POST", "/api/pwidget", `{"id":"mix-test.all",`+c.body+`}`); code != 200 {
			t.Fatalf("%s : %d %v", c.body, code, out)
		}
		if got, _ := m.last(); got != c.want {
			t.Errorf("%s : envoyé %q, attendu %q", c.body, got, c.want)
		}
	}
	_, before := m.last()
	for _, body := range []string{`"slider":0`, `"value":5`, `"slider":2,"value":5`, `"slider":3,"value":5`, `"slider":-1,"value":5`,
		`"slider":0,"value":"NaN"`, `"slider":0,"value":1e999`, `"mute":1`, `"mute":-1`, `"mute":9`, `"toggle":false`} {
		if code, _ := ask(mux, "POST", "/api/pwidget", `{"id":"mix-test.all",`+body+`}`); code < 400 {
			t.Errorf("%s accepté", body)
		}
	}
	if code, _ := ask(mux, "POST", "/api/pwidget", `{"id":"mix-test.btn"}`); code < 400 {
		t.Error("un champ absent n'est pas l'indice 0")
	}
	if got, n := m.last(); n != before {
		t.Errorf("une demande refusée est partie : %s", got)
	}
	// Les appels d'avant gardent leur effet.
	if code, _ := ask(mux, "POST", "/api/pwidget", `{"id":"mix-test.btn","button":0}`); code != 200 {
		t.Error("bouton :", code)
	}
	if got, _ := m.last(); got != "/cut a " {
		t.Errorf("bouton : %q", got)
	}
}

func TestSliderInstallChecks(t *testing.T) {
	shareApp(t)
	good := strings.Replace(mixManifest, "BASE", "http://127.0.0.1:1", 1)
	if _, err := checkPluginFile([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ old, new, msg string }{
		{`"slider":{"action":"vol"`, `"slider":{"action":"zut"`, "action « zut » inconnue"},
		{`"param":"v"`, `"param":"w"`, "pas de champ « w »"},
		{`"min":-60`, `"min":12`, "min doit être plus petit que max"},
		{`"step":0.1`, `"step":0`, "step doit être plus grand que 0"},
		{`"step":0.1`, `"step":-1`, "step doit être plus grand que 0"},
		{`"mute":{"action":"cut"`, `"mute":{"action":"zut"`, "action « zut » inconnue"},
		{`"state":"on"}`, `"state":"nul"}`, "état « nul » inconnu"},
		{`,"state":"on"}`, `}`, "bouton muet sans état"},
		{`"live":"onde"`, `"live":"nul"`, "état « nul » inconnu"},
	} {
		bad := strings.Replace(good, c.old, c.new, 1)
		if bad == good {
			t.Fatal("remplacement sans effet :", c.old)
		}
		if _, err := checkPluginFile([]byte(bad)); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Errorf("%s : %v", c.new, err)
		}
		if _, err := parsePluginFile([]byte(bad)); err != nil {
			t.Errorf("déjà installée, doit démarrer : %v", err)
		}
	}
}

func TestFullPluginPage(t *testing.T) {
	app, _, mux := newMix(t)
	const full = "w:p.mix-test.all"
	pages := cleanPages([]LauncherPage{{ID: "m", Name: "Mix", Items: []string{"w:clock", "w:p.mix-test.btn"}, Full: full}}, func(string) bool { return false })
	if pages[0].Full != full {
		t.Fatalf("page en plein perdue : %+v", pages[0])
	}
	_ = app.store.UpdateConfig(func(c *Config) { c.LauncherPages = pages })
	plat = quietPlat{plat, t.TempDir()}
	path, err := app.exportPage("m")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	file := string(b)
	if !strings.Contains(file, `mix-test`) || !strings.Contains(file, full) {
		t.Fatalf("export : %.300s", file)
	}
	// Retirée : rien n'est perdu, et la vue sait quoi dire.
	if err := uninstallPlugin("mix-test"); err != nil {
		t.Fatal(err)
	}
	again := cleanPages(app.store.Config().LauncherPages, func(string) bool { return false })
	if again[0].Full != full || len(again[0].Items) != 2 {
		t.Fatalf("connexion retirée : %+v", again[0])
	}
	if code, out := ask(mux, "GET", "/api/pwidget?page=1&id=mix-test.all", ""); code != 200 || out["gone"] != true || out["installed"] != false {
		t.Fatalf("explication : %d %v", code, out)
	}
	if code, _ := ask(mux, "GET", "/api/pwidget?id=mix-test.all", ""); code != 404 {
		t.Fatal("petit widget absent :", code)
	}
	// Chez quelqu'un d'autre : la page arrive avec sa connexion.
	app.store.UpdateConfig(func(c *Config) { c.LauncherPages = nil })
	if c := post(t, app.hImport, map[string]any{"data": file}, nil); c != 200 {
		t.Fatal("import :", c)
	}
	got := app.store.Config().LauncherPages
	if len(got) == 0 || got[len(got)-1].Full != full || !pluginKnown("mix-test") {
		t.Fatalf("import : %+v", got)
	}
}

// L'exemple de la doc s'installe tel quel.
func TestSliderDocExample(t *testing.T) {
	shareApp(t)
	for _, f := range []struct{ file, title string }{{"CONNEXIONS.md", "#### Curseurs"}, {"CONNECTIONS.md", "#### Sliders"}} {
		_, part, ok := strings.Cut(readWeb("dev/"+f.file), f.title)
		m := regexp.MustCompile("(?s)```json\r?\n(.*?)```").FindStringSubmatch(part)
		if !ok || m == nil {
			t.Fatal("exemple introuvable :", f.file)
		}
		if _, err := checkPluginFile([]byte(fmt.Sprintf(`{"id":"doc","name":"Doc","version":"1.0","http":{"base":"http://127.0.0.1:1"},%s}`, m[1]))); err != nil {
			t.Errorf("%s : %v", f.file, err)
		}
	}
}
