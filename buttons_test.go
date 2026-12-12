//go:build !windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runSC(t *testing.T, sc *Shortcut) RunReport {
	t.Helper()
	normalize(sc)
	r := NewEngine(nil).run(sc, &runCtx{ctx: context.Background(), vars: map[string]string{}})
	return r
}

func TestStateButtonMemo(t *testing.T) {
	plat = &otherPlatform{}
	buttons = &buttonStore{memo: map[string]string{}, cache: map[string]cachedState{}}
	buttons.open(t.TempDir())
	sc := &Shortcut{ID: "m1", Name: "Mode", States: &StateButton{States: []BtnState{{ID: "a", Name: "Travail"}, {ID: "b", Name: "Jeu", Color: "#FF0000"}}},
		Actions: []Action{
			{Type: "state_switch"},
			{Type: "state_case", Params: map[string]string{"label": "a"}},
			{Type: "set_var", Params: map[string]string{"name": "x", "value": "était travail ({{état}})"}},
			{Type: "state_case", Params: map[string]string{"label": "b"}},
			{Type: "set_var", Params: map[string]string{"name": "x", "value": "était jeu"}},
			{Type: "endstate"},
			{Type: "state_set", Params: map[string]string{"op": "next"}},
		}}
	if f := faceOf(sc); f.State != "a" || f.Name != "Travail" {
		t.Fatalf("état initial : %+v", f)
	}
	r := runSC(t, sc)
	if !r.OK || r.Result != "Jeu" {
		t.Fatalf("%+v", r)
	}
	if f := faceOf(sc); f.State != "b" || f.Color != "#FF0000" || f.Name != "Jeu" {
		t.Fatalf("après un appui : %+v", f)
	}
	if r := runSC(t, sc); r.Result != "Travail" {
		t.Fatalf("retour au premier état : %+v", r)
	}
	// L'état retenu survit au redémarrage.
	dir := buttons.path[:len(buttons.path)-len("/etats.json")]
	runSC(t, sc)
	b2 := &buttonStore{memo: map[string]string{}, cache: map[string]cachedState{}}
	b2.open(dir)
	if b2.memo["m1"] != "b" {
		t.Fatalf("état non retenu : %v", b2.memo)
	}
	// Un état précis.
	sc.Actions = []Action{{Type: "state_set", Params: map[string]string{"op": "a"}}}
	if r := runSC(t, sc); r.Result != "Travail" {
		t.Fatalf("%+v", r)
	}
	// Hors bouton à états : message clair.
	plain := &Shortcut{Name: "x", Actions: []Action{{Type: "state_set", Params: map[string]string{"op": "next"}}}}
	if r := runSC(t, plain); r.OK {
		t.Fatal("état sur un raccourci normal")
	}
}

func TestStateButtonSources(t *testing.T) {
	p := &otherPlatform{}
	plat = p
	buttons = &buttonStore{memo: map[string]string{}, cache: map[string]cachedState{}}
	src := findSource("wifi")
	sc := &Shortcut{ID: "w", Name: "Wi-Fi", States: &StateButton{Source: "wifi", States: src.Defaults},
		Actions: []Action{{Type: "state_set", Params: map[string]string{"op": "next"}}}}
	if f := faceOf(sc); f.State != "on" || f.Glyph != "wifi" {
		t.Fatalf("%+v", f)
	}
	if r := runSC(t, sc); !r.OK || !p.WifiOff {
		t.Fatalf("Wi-Fi non coupé : %+v", r)
	}
	if f := faceOf(sc); f.State != "off" || f.Color != "#8E8E93" {
		t.Fatalf("%+v", f)
	}
	// Changé ailleurs : le bouton suit.
	_ = p.SetWifiRadio(true)
	buttons.forget("wifi")
	if f := faceOf(sc); f.State != "on" {
		t.Fatalf("ne suit pas Windows : %+v", f)
	}
	// Clavier : un état par langue.
	kb := findSource("keyboard")
	if len(kb.Defaults) != 2 || kb.Defaults[1].Glyph != "t:EN" {
		t.Fatalf("%+v", kb.Defaults)
	}
	ksc := &Shortcut{ID: "k", Name: "Clavier", States: &StateButton{Source: "keyboard", States: kb.Defaults},
		Actions: []Action{{Type: "state_set", Params: map[string]string{"op": "next"}}}}
	if r := runSC(t, ksc); r.Result != "English" || p.Layout != "en-US" {
		t.Fatalf("%+v %s", r, p.Layout)
	}
	// Micro, son, thème.
	for _, id := range []string{"mic", "sound", "theme"} {
		s := findSource(id)
		x := &Shortcut{ID: id, Name: id, States: &StateButton{Source: id, States: s.Defaults}, Actions: []Action{{Type: "state_set"}}}
		before := faceOf(x).State
		if r := runSC(t, x); !r.OK {
			t.Fatalf("%s : %+v", id, r)
		}
		buttons.forget(id)
		if after := faceOf(x).State; after == before {
			t.Fatalf("%s n'a pas changé (%s)", id, after)
		}
	}
	if !p.MicMuted || !p.Muted || !p.Dark {
		t.Fatalf("états simulés : %+v", p)
	}
	// Étapes seules.
	for _, a := range []Action{{Type: "wifi", Params: map[string]string{"op": "off"}}, {Type: "mic", Params: map[string]string{"op": "unmute"}},
		{Type: "keyboard_layout", Params: map[string]string{"lang": "FR"}}} {
		if r := runSC(t, &Shortcut{Name: "x", Actions: []Action{a}}); !r.OK {
			t.Fatalf("%s : %+v", a.Type, r)
		}
	}
	if !p.WifiOff || p.MicMuted || p.Layout != "fr-FR" {
		t.Fatalf("étapes seules : %+v", p)
	}
	if r := runSC(t, &Shortcut{Name: "x", Actions: []Action{{Type: "keyboard_layout", Params: map[string]string{"lang": "de"}}}}); r.OK {
		t.Fatal("langue absente acceptée")
	}
}

func TestStateButtonNormalize(t *testing.T) {
	sc := &Shortcut{Image: "../evil.png", States: &StateButton{States: []BtnState{{ID: "x"}, {ID: "x"}, {ID: "", Image: "nope"}}}}
	normalize(sc)
	if sc.Image != "" || sc.States.States[1].ID == "x" || sc.States.States[2].ID == "" || sc.States.States[2].Image != "" {
		t.Fatalf("%+v %+v", sc.Image, sc.States.States)
	}
	sc2 := &Shortcut{States: &StateButton{}}
	normalize(sc2)
	if sc2.States != nil {
		t.Fatal("bouton sans état gardé")
	}
	if _, err := parseFlow([]Action{{Type: "state_switch"}, {Type: "set_var"}, {Type: "endstate"}}); err == nil {
		t.Fatal("étape hors « Quand l'état est » acceptée")
	}
}

func TestShareImages(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DECLIC_DATA", dir)
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("données")...)
	saveSharedImages(map[string][]byte{"0123456789abcdef0123.png": png}) // nom faux : ignoré
	rr := httptestUpload(t, png)
	if rr == "" {
		t.Fatal("pas d'identifiant")
	}
	sc := &Shortcut{Name: "x", Image: rr, States: &StateButton{States: []BtnState{{ID: "a", Image: rr}, {ID: "b"}}}}
	imgs := shortcutImages([]*Shortcut{sc})
	if len(imgs) != 1 {
		t.Fatalf("%v", len(imgs))
	}
	_ = os.RemoveAll(imagesDir())
	saveSharedImages(imgs)
	if _, err := os.Stat(filepath.Join(imagesDir(), rr)); err != nil {
		t.Fatal("image non restaurée")
	}
	if entries, _ := os.ReadDir(imagesDir()); len(entries) != 1 {
		t.Fatal("image au nom faux enregistrée")
	}
}

func httptestUpload(t *testing.T, b []byte) string {
	rec := httptest.NewRecorder()
	hImageUpload(rec, httptest.NewRequest("POST", "/api/images", bytes.NewReader(b)))
	var out struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.ID
}

func TestRecoverHTTP(t *testing.T) {
	rec := httptest.NewRecorder()
	func() {
		defer recoverHTTP(rec, httptest.NewRequest("GET", "/api/x", nil))
		var m map[string]int
		m["boum"] = 1 // panne volontaire
	}()
	if rec.Code != 500 || !bytes.Contains(rec.Body.Bytes(), []byte("declic.log")) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestPrettyAppID(t *testing.T) {
	for in, want := range map[string]string{"Spotify.exe": "Spotify", "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify": "Spotify", "msedge": "Edge", "": "", `C:\x\Cider.exe`: "Cider"} {
		if got := prettyAppID(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}

func TestProcessNameOf(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Program Files\WordCraft\WordCraft.exe`: "WordCraft",
		`"C:\Apps\cider.exe"`:                      "cider",
		"Spotify.exe":                              "Spotify",
		"obs64":                                    "obs64",
		"":                                         "",
	} {
		if got := processNameOf(in); got != want {
			t.Errorf("processNameOf(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestAppSourceNeedsApp(t *testing.T) {
	if sourceFor(&StateButton{Source: "app"}) != nil {
		t.Fatal("sans appli choisie, pas de source")
	}
	if s := sourceFor(&StateButton{Source: "app", App: &AppRef{Process: "Cider"}}); s == nil || s.ID != "app:cider.exe" {
		t.Fatalf("source inattendue : %+v", s)
	}
}

func TestModulesOff(t *testing.T) {
	c := Config{ClipHistory: true, BridgeEnabled: true, SortEnabled: true}
	if !c.ClipOn() || !c.BridgeOn() || !c.SortOn() || !c.AbbrevsOn() || c.PaletteHotkey() == "" {
		t.Fatal("tout doit être actif par défaut")
	}
	c.ModulesOff = cleanModules([]string{"clipboard", "phone", "sort", "abbrevs", "search", "inconnu", "phone"})
	if len(c.ModulesOff) != 5 {
		t.Fatalf("modules nettoyés : %v", c.ModulesOff)
	}
	if c.ClipOn() || c.BridgeOn() || c.SortOn() || c.AbbrevsOn() || c.PaletteHotkey() != "" {
		t.Fatal("une fonction masquée doit être arrêtée")
	}
}

func TestMergeVisible(t *testing.T) {
	vis := func(id string) bool { return id != "h1" && id != "h2" }
	got := mergeVisible([]string{"a", "h1", "b", "c", "h2"}, []string{"c", "a", "w:media"}, vis)
	if strings.Join(got, ",") != "c,h1,a,w:media,h2" {
		t.Fatalf("fusion : %v", got)
	}
	pages := cleanPages([]LauncherPage{{ID: "p", Name: "P", Items: []string{"a", "w:media", "w:inconnu", "a"}, Cols: 12, PhoneCols: 3,
		Sizes: map[string]string{"w:media": "l", "w:perf": "w", "a": "l"}, PhoneOwn: true}}, func(id string) bool { return id == "a" })
	p := pages[0]
	if strings.Join(p.Items, ",") != "a,w:media" || p.Cols != 0 || p.PhoneCols != 3 || len(p.Sizes) != 1 || strings.Join(p.PhoneItems, ",") != "a,w:media" {
		t.Fatalf("page nettoyée : %+v", p)
	}
}
