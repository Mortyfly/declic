package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Ces tests tournent aussi sous Windows : données dans un dossier à part.
func shareApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DECLIC_DATA", dir)
	oldPlat, oldPlugins := plat, plugins
	plat = newPlatform()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	plugins = NewPlugins(dir, builtinPlugins)
	t.Cleanup(func() { plugins.StopAll(); plat, plugins = oldPlat, oldPlugins })
	return &App{store: st, engine: NewEngine(st), secret: "secret-de-test-123456"}
}

func post(t *testing.T, h http.HandlerFunc, body any, out any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("POST", "/", strings.NewReader(string(b))))
	if out != nil && w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code
}

const statsManifest = `{"id":"perf-test","name":"Perf","version":"1.0",
 "settings":[{"key":"port","label":"Port","kind":"number","default":"PORT"}],
 "http":{"base":"http://127.0.0.1:{{port}}","every":1},
 "actions":[{"id":"sum","name":"Résumé","request":{"path":"/s","result":"fps"}}],
 "states":[{"id":"fps","name":"FPS","kind":"text","poll":{"path":"/s","value":"fps"}},
  {"id":"vram","name":"VRAM","kind":"text","poll":{"path":"/s","value":"vram"}},
  {"id":"pct","name":"VRAM %","kind":"text","poll":{"path":"/s","value":"pct"}}],
 "widgets":[{"id":"all","name":"Tout","kind":"stats","values":[
  {"label":"FPS","state":"fps","alertBelow":30},
  {"label":"VRAM","state":"vram","unit":"Go","level":"pct","max":100,"alertAbove":95}]}]}`

// Un seul fichier : connexion, raccourci qui s'en sert, page et applis liées.
func TestSharedPageBringsItsPlugin(t *testing.T) {
	app := shareApp(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"fps":"≈ 28","vram":"9,2 / 10,6","pct":"87"}`))
	}))
	defer srv.Close()
	manifest := strings.Replace(statsManifest, "PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:], 1)
	file := `{"declic":1,"plugins":[` + manifest + `],"shortcuts":[{"name":"Dire","actions":[{"type":"perf-test.sum"}]}],
	 "page":{"name":"Jeu","items":["w:p.perf-test.all","#0"],"apps":"larp.exe","appsMode":"open"}}`

	var info importInfo
	if c := post(t, app.hImportPreview, map[string]any{"data": file}, &info); c != 200 {
		t.Fatal("aperçu :", c)
	}
	if info.Page != "Jeu" || len(info.Plugins) != 1 || !info.Plugins[0].Ready || info.Plugins[0].Installed || len(info.Missing) != 0 {
		t.Fatalf("aperçu : %+v", info)
	}
	if info.Plugins[0].Host != srv.URL {
		t.Errorf("adresse annoncée : %s", info.Plugins[0].Host)
	}
	if pluginKnown("perf-test") {
		t.Fatal("l'aperçu ne doit rien installer")
	}
	var res struct {
		Added []*Shortcut
		Page  string
	}
	if c := post(t, app.hImport, map[string]any{"data": file}, &res); c != 200 || len(res.Added) != 1 {
		t.Fatalf("import : %d %+v", c, res)
	}
	pages := app.store.Config().LauncherPages
	pg := pages[len(pages)-1]
	if pg.ID != res.Page || len(pg.Items) != 2 || pg.Apps != "larp" || pg.AppsMode != "open" {
		t.Fatalf("page : %+v", pg)
	}
	for i := 0; i < 60; i++ {
		if v, _ := plugins.State("perf-test.pct"); v == "87" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("3 états au même endroit : %d requêtes au lieu d'une", n)
	}
	wd, m, _ := plugins.Widget("perf-test.all")
	got := statValues(m.ID, wd)
	if !got[0].Hot || got[0].Pct != -1 || got[1].Hot || got[1].Pct != 87 || got[1].Value != "9,2 / 10,6" {
		t.Fatalf("mesures : %+v", got)
	}
	// L'export rejoint la connexion, et rien des réglages.
	raw := pluginsToShare(res.Added, nil)
	if len(raw) != 1 || !json.Valid(raw[0]) {
		t.Fatalf("export : %s", raw)
	}
}

func TestSharedPluginNeverReplaces(t *testing.T) {
	app := shareApp(t)
	mine := strings.Replace(statsManifest, "PORT", "1", 1)
	if _, err := installPlugin([]byte(mine)); err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(mine, "http://127.0.0.1:{{port}}", "http://ailleurs.example", 1)
	file := `{"declic":1,"plugins":[` + other + `],"page":{"name":"P","items":["w:p.perf-test.all"]}}`
	if c := post(t, app.hImport, map[string]any{"data": file}, nil); c != 200 {
		t.Fatal("page sans raccourci refusée :", c)
	}
	if m := plugins.entries["perf-test"].impl.Manifest(); m.HTTP.Base != "http://127.0.0.1:{{port}}" {
		t.Fatalf("connexion remplacée : %s", m.HTTP.Base)
	}
	// Même avec un numéro plus récent : l'adresse a changé.
	post(t, app.hImport, map[string]any{"data": strings.Replace(file, `"version":"1.0"`, `"version":"9.0"`, 1)}, nil)
	if m := plugins.entries["perf-test"].impl.Manifest(); m.Version != "1.0" {
		t.Fatal("connexion remplacée par une autre adresse")
	}
	if b, _ := os.ReadFile(pluginsDir() + "/perf-test.declicplugin"); string(b) != mine {
		t.Fatal("fichier de la connexion remplacé")
	}
	// Même adresse et version plus récente : mise à jour, réglages gardés.
	off := false
	_ = plugins.Configure("perf-test", &off, map[string]string{"port": "4242"}, nil)
	newer := strings.Replace(mine, `"version":"1.0"`, `"version":"1.1"`, 1)
	post(t, app.hImport, map[string]any{"data": `{"declic":1,"plugins":[` + newer + `],"page":{"name":"P","items":["w:p.perf-test.all"]}}`}, nil)
	if m := plugins.entries["perf-test"].impl.Manifest(); m.Version != "1.1" {
		t.Fatal("connexion pas mise à jour")
	}
	if plugins.settingsLocked("perf-test")["port"] != "4242" || pluginRunning("perf-test") {
		t.Fatal("réglages ou activation perdus")
	}
}

func TestMissingPluginAnnounced(t *testing.T) {
	app := shareApp(t)
	var info importInfo
	post(t, app.hImportPreview, map[string]any{"data": `{"declic":1,"page":{"name":"P","items":["w:p.absente.x","w:media"]}}`}, &info)
	if strings.Join(info.Missing, ",") != "absente" {
		t.Fatalf("connexion absente non signalée : %+v", info)
	}
	if _, err := parseShare([]byte(`{"declic":1,"shortcuts":[{"name":"A","actions":[{"type":"absente.x"}]}]}`)); err == nil || !strings.Contains(err.Error(), "absente") {
		t.Fatalf("étape d'une connexion absente : %v", err)
	}
}

func TestWidgetStateChecked(t *testing.T) {
	bad := strings.Replace(statsManifest, `"state":"fps","alertBelow"`, `"state":"zzz","alertBelow"`, 1)
	if _, err := checkPluginFile([]byte(bad)); err == nil || !strings.Contains(err.Error(), "zzz") {
		t.Fatalf("état inconnu accepté : %v", err)
	}
	if _, err := parsePluginFile([]byte(bad)); err != nil {
		t.Fatalf("une connexion déjà installée doit continuer de se charger : %v", err)
	}
	for _, f := range []string{"exemple.declicplugin", "example.declicplugin"} {
		if _, err := checkPluginFile([]byte(readWeb("dev/" + f))); err != nil {
			t.Errorf("%s : %v", f, err)
		}
	}
	for _, p := range builtinPlugins {
		if err := checkWidgetStates(p.Manifest()); err != nil {
			t.Error(err)
		}
	}
}
