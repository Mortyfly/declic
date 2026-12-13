//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHTTPPlugin(t *testing.T) {
	setup(t)
	var mu sync.Mutex
	on := false
	var lastBody, lastAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		lastAuth = r.Header.Get("Authorization")
		switch {
		case r.URL.Path == "/api/states/light.salon":
			st := "off"
			if on {
				st = "on"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"state": st, "attributes": map[string]any{"brightness": 120}})
		case r.URL.Path == "/api/services/light/toggle" && r.Method == "POST":
			b, _ := io.ReadAll(r.Body)
			lastBody = string(b)
			on = !on
			_, _ = w.Write([]byte(`[{"entity_id":"light.salon"}]`))
		case r.URL.Path == "/api/states":
			_, _ = w.Write([]byte(`[{"entity_id":"light.salon"},{"entity_id":"switch.cafe"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	manifest := `{"id":"ha-test","name":"Maison","version":"1.0","description":"test",
	 "settings":[{"key":"host","label":"Adresse","kind":"text"},{"key":"token","label":"Jeton","kind":"text"},{"key":"entity","label":"Entité","kind":"text","default":"light.salon"}],
	 "http":{"base":"http://{{host}}","headers":{"Authorization":"Bearer {{token}}"},"every":1},
	 "actions":[{"id":"toggle","name":"Basculer","fields":[{"key":"entity","label":"Entité","kind":"text","suggest":"entities"}],
	   "request":{"method":"POST","path":"/api/services/light/toggle","body":"{\"entity_id\":\"{{entity}}\"}","result":"0.entity_id"}},
	   {"id":"evil","name":"x","request":{"path":"//evil.example/steal"}}],
	 "states":[{"id":"light","name":"Lumière","kind":"bool","poll":{"path":"/api/states/{{entity}}","value":"state"},
	   "setOn":{"action":"toggle"},"setOff":{"action":"toggle"}}],
	 "options":{"entities":{"path":"/api/states","list":"[].entity_id"}},
	 "widgets":[{"id":"lampe","name":"Lampe","kind":"toggle","state":"light"},{"id":"btn","name":"Boutons","kind":"buttons","buttons":[{"label":"Basculer","action":"toggle","params":{"entity":"light.salon"}}]}]}`
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	m, err := installPlugin([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := defFor("ha-test.toggle"); !ok {
		t.Fatal("étape de la connexion absente du catalogue")
	}
	on1 := true
	if err := plugins.Configure(m.ID, &on1, map[string]string{"host": host, "token": "abc"}, nil); err != nil {
		t.Fatal(err)
	}
	waitState := func(want string) {
		for i := 0; i < 40; i++ {
			if v, _ := plugins.State("ha-test.light"); v == want {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		v, _ := plugins.State("ha-test.light")
		t.Fatalf("état %q, attendu %q", v, want)
	}
	waitState(T("non"))
	res, err := plugins.Do(context.Background(), "ha-test", "toggle", map[string]string{"entity": `light."salon"`})
	if err != nil || res != "light.salon" {
		t.Fatalf("action : %q %v", res, err)
	}
	mu.Lock()
	if lastBody != `{"entity_id":"light.\"salon\""}` || lastAuth != "Bearer abc" {
		t.Fatalf("requête : %s / %s", lastBody, lastAuth)
	}
	mu.Unlock()
	waitState(T("oui"))
	if _, err := plugins.Do(context.Background(), "ha-test", "evil", nil); err == nil {
		t.Fatal("adresse hors de l'appli acceptée")
	}
	opts, err := plugins.entries["ha-test"].impl.Options(context.Background(), "entities")
	if err != nil || strings.Join(opts, ",") != "light.salon,switch.cafe" {
		t.Fatalf("options : %v %v", opts, err)
	}
	if !isWidgetItem("w:p.ha-test.lampe") || isWidgetItem("w:p.ha-test.rien") {
		t.Fatal("widget de connexion")
	}
	if err := uninstallPlugin("ha-test"); err != nil {
		t.Fatal(err)
	}
	if _, ok := defFor("ha-test.toggle"); ok {
		t.Fatal("étape restée après désinstallation")
	}
}

func TestPluginFileValidation(t *testing.T) {
	for _, bad := range []string{`{}`, `{"id":"obs","name":"x","http":{"base":"http://a"}}`, `{"id":"ok","name":"x","http":{"base":"ftp://a"}}`,
		`{"id":"ok","name":"x","http":{"base":"http://a"},"actions":[{"id":"a"}]}`} {
		if _, err := parsePluginFile([]byte(bad)); err == nil {
			t.Errorf("accepté : %s", bad)
		}
	}
}

func TestJSONPath(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"a":[{"b":1},{"b":"x"}],"c":{"d":true}}`), &v)
	if jsonString(jsonPath(v, "a.1.b")) != "x" || jsonString(jsonPath(v, "c.d")) != "true" || jsonString(jsonPath(v, "a.[].b")) != `[1,"x"]` {
		t.Fatal("chemins JSON")
	}
}

func TestFillJSON(t *testing.T) {
	vals := map[string]string{"on": "t", "b": "true", "n": "128", "s": `a"b`, "obj": `{"x":1}`}
	got := fillJSON(`{"on": {{on}}, "b": {{b}}, "n": {{n}}, "s": "{{s}}", "o": {{obj}}, "q": {{s}}}`, vals)
	want := `{"on": "t", "b": true, "n": 128, "s": "a\"b", "o": {"x":1}, "q": "a\"b"}`
	if got != want {
		t.Fatalf("%s\n%s", got, want)
	}
}

func TestExamplePluginValid(t *testing.T) {
	for _, lang := range []string{"fr", "en"} {
		f := devDocFiles(lang)
		if _, err := parsePluginFile([]byte(readWeb("dev/" + f[0]))); err != nil {
			t.Fatal(lang, err)
		}
		if !strings.Contains(readWeb("dev/"+f[1]), "widgets") {
			t.Fatal("documentation absente :", lang)
		}
	}
}

func TestSteamGames(t *testing.T) {
	setup(t)
	root, lib2 := t.TempDir(), t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "steamapps"), 0o755)
	_ = os.MkdirAll(filepath.Join(lib2, "steamapps"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"), []byte(`"libraryfolders" { "0" { "path" "`+root+`" } "1" { "path" "`+lib2+`" } }`), 0o644)
	_ = os.WriteFile(filepath.Join(root, "steamapps", "appmanifest_570.acf"), []byte(`"AppState" { "appid" "570" "name" "Dota 2" }`), 0o644)
	_ = os.WriteFile(filepath.Join(lib2, "steamapps", "appmanifest_1145360.acf"), []byte(`"AppState" { "appid" "1145360" "name" "Hades" }`), 0o644)
	_ = os.WriteFile(filepath.Join(lib2, "steamapps", "appmanifest_228980.acf"), []byte(`"AppState" { "appid" "228980" "name" "Steamworks Common Redistributables" }`), 0o644)
	steamTestRoot = root
	defer func() { steamTestRoot = "" }()
	s := &steamPlugin{}
	opts, _ := s.Options(context.Background(), "games")
	if strings.Join(opts, ",") != "Dota 2,Hades" {
		t.Fatalf("jeux : %v", opts)
	}
	if name, err := s.Do(context.Background(), "launch", map[string]string{"game": "had"}); err != nil || name != "Hades" {
		t.Fatalf("lancer : %q %v", name, err)
	}
	if _, err := s.Do(context.Background(), "launch", map[string]string{"game": "Zelda"}); err == nil {
		t.Fatal("jeu inconnu accepté")
	}
}

func TestBuiltinConnectorsValid(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range builtinPlugins {
		m := p.Manifest()
		if ids[m.ID] {
			t.Fatalf("connexion en double : %s", m.ID)
		}
		ids[m.ID] = true
	}
	for _, id := range []string{"obs", "homeassistant", "elgato", "wled", "shelly", "nanoleaf", "hue", "govee", "vlc", "steam", "voicemeeter"} {
		if !ids[id] {
			t.Errorf("connexion absente : %s", id)
		}
	}
	if _, ok := defFor("homeassistant.toggle"); !ok {
		t.Fatal("étapes Home Assistant absentes du catalogue")
	}
}

func TestPluginRedirectStaysOnHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("fuite")) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusFound)
	}))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/a", nil)
	if resp, err := pluginHTTPClient.Do(req); err == nil {
		resp.Body.Close()
		t.Fatal("redirection vers une autre adresse suivie")
	}
}

func TestImportRisksCoverFilesAndConnections(t *testing.T) {
	pv := previewImport([]*Shortcut{{Name: "x", Actions: []Action{{Type: "file_append"}, {Type: "ntfy"}, {Type: "wled.power"}}}})
	if len(pv[0].Risks) != 3 {
		t.Fatalf("%v", pv[0].Risks)
	}
}
