//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFileMenuTargets(t *testing.T) {
	got := fileMenuTargets("images")
	if !slices.Contains(got, ".jpg") || !slices.Contains(got, ".heic") {
		t.Fatal(got)
	}
	got = fileMenuTargets("all, folders, .PDF, ../evil, jpg;jpg")
	want := []string{"*", "Directory", ".pdf", ".jpg"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if len(fileMenuTargets("")) != 0 {
		t.Fatal("vide")
	}
}

func TestMenuRunsBatchOrPerFile(t *testing.T) {
	app, _ := setup(t)
	batch := &Shortcut{ID: "b", Name: "B", Menu: &FileMenu{Types: "all", Batch: true}, Actions: []Action{act("text", "text", "[{{entrée}}]")}}
	single := &Shortcut{ID: "s", Name: "S", Menu: &FileMenu{Types: "all"}, Actions: []Action{act("text", "text", "[{{entrée}}]")}}
	_ = app.store.Put(batch)
	_ = app.store.Put(single)
	// Windows lance Declic.exe une fois par fichier : les appels arrivent séparément.
	app.queueMenuRun("b", []string{`C:\a.jpg`})
	app.queueMenuRun("b", []string{`C:\b.jpg`})
	app.queueMenuRun("s", []string{`C:\a.jpg`})
	app.queueMenuRun("s", []string{`C:\b.jpg`})
	time.Sleep(1500 * time.Millisecond)
	var results []string
	for _, r := range app.engine.History() {
		results = append(results, r.Name+"="+r.Result)
	}
	j := strings.Join(results, "|")
	if !strings.Contains(j, "B=[C:\\a.jpg\nC:\\b.jpg]") || strings.Count(j, "S=") != 2 || strings.Count(j, "B=") != 1 {
		t.Fatalf("%q", results)
	}
	if entries := app.menuEntries(); len(entries) != 2 {
		t.Fatal(entries)
	}
}

func TestMenuTemplates(t *testing.T) {
	app, p := setup(t)
	dir := t.TempDir()
	txt := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(txt, []byte("Liste de courses"), 0o644)
	img := filepath.Join(dir, "capture.png")
	_ = os.WriteFile(img, pngBytes(40, 20), 0o644)
	get := func(key string) *Shortcut {
		for _, tp := range templates {
			if tp.Key == key {
				return templateShortcut(tp)
			}
		}
		t.Fatal("modèle absent", key)
		return nil
	}
	sc := get("menu-text")
	if sc.Menu == nil || !slices.Contains(fileMenuTargets(sc.Menu.Types), ".txt") {
		t.Fatal("menu du modèle")
	}
	if r := app.engine.Run(sc, txt, "menu clic droit"); !r.OK {
		t.Fatal(r.Error)
	}
	if c, _ := p.ClipboardGet(); c != "Liste de courses" {
		t.Fatal(c)
	}
	if r := app.engine.Run(sc, img, "menu clic droit"); !r.OK {
		t.Fatal(r.Error)
	}
	if c, _ := p.ClipboardGet(); c != "texte reconnu" {
		t.Fatal("ocr", c)
	}
	png := get("menu-jpeg")
	if r := app.engine.Run(png, img, "menu clic droit"); !r.OK || !strings.HasSuffix(r.Result, ".jpg") {
		t.Fatalf("%+v", r)
	}
	for _, k := range []string{"menu-png", "menu-shrink", "menu-rotate", "menu-phone", "menu-path"} {
		if s := get(k); s.Menu == nil || len(fileMenuTargets(s.Menu.Types)) == 0 {
			t.Fatal(k)
		}
	}
}

func TestLauncherPages(t *testing.T) {
	dir := t.TempDir()
	plat = &otherPlatform{}
	list := []*Shortcut{
		{ID: "a", Name: "A", Order: 0, Groups: []string{"Jeux"}},
		{ID: "b", Name: "B", Order: 1, Groups: []string{"Travail", "Jeux"}},
	}
	b, _ := json.Marshal(list)
	_ = os.WriteFile(filepath.Join(dir, "shortcuts.json"), b, 0o600)
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	pg := s.Config().LauncherPages
	if len(pg) != 3 || pg[0].Name != "Favoris" || pg[1].Name != "Jeux" || len(pg[1].Items) != 2 || pg[2].Name != "Travail" {
		t.Fatalf("%+v", pg)
	}
	if !s.Config().Onboarded {
		t.Fatal("raccourcis existants : assistant déjà fait")
	}
	// un nouveau raccourci arrive en favori, une suppression le retire partout
	_ = s.Put(&Shortcut{ID: "c", Name: "C"})
	if !slices.Contains(s.Config().LauncherPages[0].Items, "c") {
		t.Fatal("pas en favori")
	}
	_, _ = s.Delete("b")
	for _, p := range s.Config().LauncherPages {
		if slices.Contains(p.Items, "b") {
			t.Fatal("encore dans", p.Name)
		}
	}
	// l'éditeur envoie des pages : identifiants inconnus filtrés
	app := &App{store: s, engine: NewEngine(s)}
	app.bridge = &Bridge{app: app}
	rr := httptest.NewRecorder()
	app.hConfig(rr, httptest.NewRequest("PUT", "/api/config", strings.NewReader(`{"launcherPages":[{"id":"x","name":"  Maison ","items":["a","zz","a"]}]}`)))
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	pg = s.Config().LauncherPages
	if len(pg) != 1 || pg[0].Name != "Maison" || !slices.Equal(pg[0].Items, []string{"a"}) {
		t.Fatalf("%+v", pg)
	}
}

func TestRemoteVersionStamp(t *testing.T) {
	app, _ := setup(t)
	rr := bridgeReq(t, app.bridge.routes(), "GET", "/r/"+app.store.Config().Token, "", "", nil)
	if !strings.Contains(rr.Body.String(), `const VERSION = "`+version+`"`) {
		t.Fatal("version absente de la télécommande")
	}
}
