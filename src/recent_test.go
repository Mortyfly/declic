//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppFilesAndPin(t *testing.T) {
	app, p := setup(t)
	l := NewLauncher(app)
	app.launcher = l
	dir := t.TempDir()
	mk := func(name string) string {
		f := filepath.Join(dir, name)
		_ = os.WriteFile(f, []byte("x"), 0o644)
		return f
	}
	a, b, c, d := mk("rapport.docx"), mk("budget.xlsx"), mk("lettre.docx"), mk("notes.txt")
	now := time.Now()
	p.Recent = []RecentFile{{Path: a, At: now.Add(-time.Hour)}, {Path: b, At: now}, {Path: c, At: now.Add(-time.Minute), App: "winword.exe"},
		{Path: d, At: now}, {Path: a, At: now.Add(-2 * time.Hour)}, {Path: filepath.Join(dir, "disparu.docx"), At: now}}
	p.ExtExe = map[string]string{".docx": `C:\Office\WINWORD.EXE`, ".xlsx": `C:\Office\EXCEL.EXE`, ".txt": `C:\Windows\notepad.exe`}
	word := appItem(AppEntry{Name: "Word", Target: `C:\Menu\Word.lnk`, Exe: `C:\Office\WINWORD.EXE`})
	l.remember([]*LItem{word})
	files, err := l.AppFiles(word.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Title)
	}
	if strings.Join(names, ",") != "lettre.docx,rapport.docx" {
		t.Fatalf("fichiers de Word : %v", names)
	}
	if _, err := l.Run(files[0].ID, "open"); err != nil {
		t.Fatal(err)
	}
	sc, created, err := l.PinApp(word.ID)
	if err != nil || !created || sc.PinnedApp != word.target {
		t.Fatalf("épingler : %+v %v %v", sc, created, err)
	}
	// Une touche à états : verte si Word tourne, ouvre sinon, premier plan sinon.
	if sc.States == nil || sc.States.Source != "app" || sc.States.App.Process != "WINWORD" || sc.States.App.Target != word.target ||
		len(sc.Actions) != 1 || sc.Actions[0].Type != "state_set" || sc.States.States[0].Color != appOnColor {
		t.Fatalf("touche d'appli : %+v %+v", sc.States, sc.Actions)
	}
	if _, err := parseFlow(sc.Actions); err != nil {
		t.Fatal(err)
	}
	// Ancienne appli épinglée (0.17) : devient une touche à états.
	old := &Shortcut{ID: "vieux", Name: "Notes", PinnedApp: `C:\Windows\notepad.exe`, Actions: []Action{{Type: "open", Params: map[string]string{"target": `C:\Windows\notepad.exe`}}}}
	_ = app.store.Put(old)
	app.upgradePinnedApps()
	if got, _ := app.store.Get("vieux"); got.States == nil || got.States.App.Process != "notepad" {
		t.Fatalf("migration : %+v", got.States)
	}
	// Touche créée par la 0.19.0 (premier plan) : devient un interrupteur.
	v19 := &Shortcut{ID: "v19", Name: "Discord", PinnedApp: `C:\x\Discord.lnk`, States: &StateButton{Source: "app", App: &AppRef{Process: "Discord", Target: `C:\x\Discord.lnk`}, States: []BtnState{{ID: "on", Name: "Discord"}, {ID: "off", Name: "Discord"}}},
		Actions: []Action{{Type: "state_switch"}, {Type: "state_case"}, {Type: "open"}, {Type: "state_case"}, {Type: "window", Params: map[string]string{"op": "focus_app"}}, {Type: "endstate"}}}
	_ = app.store.Put(v19)
	app.upgradePinnedApps()
	if got, _ := app.store.Get("v19"); len(got.Actions) != 1 || got.Actions[0].Type != "state_set" {
		t.Fatalf("migration 0.19 : %+v", got.Actions)
	}
	if _, created, _ := l.PinApp(word.ID); created {
		t.Fatal("épinglé deux fois")
	}
	if _, err := l.Run(word.ID, "open"); err != nil {
		t.Fatal(err)
	}
	rec := l.RecentAppItems(5)
	if len(rec) != 1 || rec[0].Title != "Word" {
		t.Fatalf("récents : %+v", rec)
	}
}

func TestPageExportImport(t *testing.T) {
	app, p := setup(t)
	p.Folders = map[string]string{"downloads": t.TempDir()}
	a := &Shortcut{ID: "a1", Name: "Un", Actions: []Action{act("notify", "text", "1")}}
	b := &Shortcut{ID: "b1", Name: "Deux", Actions: []Action{act("notify", "text", "2")}}
	_ = app.store.Put(a)
	_ = app.store.Put(b)
	_ = app.store.UpdateConfig(func(c *Config) {
		c.LauncherPages = append(c.LauncherPages, LauncherPage{ID: "pg", Name: "Stream", Items: []string{"w:media", "b1", "a1"}, Cols: 5, Sizes: map[string]string{"w:media": "l"}})
	})
	path, err := app.exportPage("pg")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	list, page, err := parseShareFull(data)
	if err != nil || len(list) != 2 || page == nil || strings.Join(page.Items, ",") != "w:media,#0,#1" {
		t.Fatalf("export : %v %+v %v", len(list), page, err)
	}
	added, _ := app.importShortcuts(list)
	app.importPage(page, added)
	var got *LauncherPage
	for _, pg := range app.store.Config().LauncherPages {
		if pg.Name == "Stream (2)" {
			c := pg
			got = &c
		}
	}
	if got == nil || len(got.Items) != 3 || got.Items[1] != added[0].ID || got.Cols != 5 || got.Sizes["w:media"] != "l" {
		t.Fatalf("import : %+v", got)
	}
}

func TestWebhookTrigger(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	sc := &Shortcut{ID: "h1", Name: "Hook", Actions: []Action{act("notify", "text", "{{entrée}}")}, Triggers: []Trigger{{Type: "webhook"}}}
	_ = app.store.Put(sc)
	got, _ := app.store.Get("h1")
	secret := got.Triggers[0].Match
	if len(secret) < 16 {
		t.Fatalf("secret : %q", secret)
	}
	srv := httptest.NewServer(app.bridge.routes())
	defer srv.Close()
	r, _ := http.Post(srv.URL+"/hook/"+secret, "text/plain", strings.NewReader("bonjour"))
	if r.StatusCode != 200 {
		t.Fatalf("appel : %d", r.StatusCode)
	}
	r, _ = http.Get(srv.URL + "/hook/0123456789abcdef0123")
	if r.StatusCode != 404 {
		t.Fatalf("mauvais secret : %d", r.StatusCode)
	}
	for i := 0; i < 40; i++ {
		time.Sleep(50 * time.Millisecond)
		if strings.Contains(strings.Join(p.EventsCopy(), "|"), "bonjour") {
			return
		}
	}
	t.Fatalf("raccourci non lancé : %v", p.EventsCopy())
}

func TestRecentAppsOneEntryPerProgram(t *testing.T) {
	r := &recentApps{}
	exe := `C:\Program Files\Google\Chrome\Application\chrome.exe`
	r.note(RecentApp{Name: "Google Chrome", Target: `C:\ProgramData\Microsoft\Windows\Start Menu\Programs\Google Chrome.lnk`, Exe: exe, Icon: "chrome.ico"})
	r.note(RecentApp{Name: "Notes", Target: `C:\Windows\notepad.exe`, Exe: `C:\Windows\notepad.exe`})
	r.note(RecentApp{Name: "Chrome", Target: `C:\Users\x\Desktop\Chrome.lnk`, Exe: exe})
	r.note(RecentApp{Name: "chrome", Target: exe, Exe: exe}) // l'exe ouvert seul
	got := r.all()
	if len(got) != 2 {
		t.Fatalf("attendu 2 applis, obtenu %d : %+v", len(got), got)
	}
	if got[0].Name != "Chrome" || !strings.HasSuffix(got[0].Target, `Desktop\Chrome.lnk`) {
		t.Fatalf("l'exe doit garder le nom et la cible du raccourci : %+v", got[0])
	}
}

func TestNoteLaunchedFile(t *testing.T) {
	d := t.TempDir()
	web := filepath.Join(d, "Site.url")
	game := filepath.Join(d, "Jeu.url")
	doc := filepath.Join(d, "notes.txt")
	_ = os.WriteFile(web, []byte("[InternetShortcut]\r\nURL=https://example.com\r\n"), 0o644)
	_ = os.WriteFile(game, []byte("[InternetShortcut]\r\nURL=steam://rungameid/42\r\n"), 0o644)
	_ = os.WriteFile(doc, []byte("x"), 0o644)
	l := &Launcher{}
	for _, p := range []string{web, game, doc} {
		l.noteLaunchedFile(p)
	}
	got := l.recents.all()
	if len(got) != 1 || got[0].Name != "Jeu" {
		t.Fatalf("seul le jeu compte comme appli : %+v", got)
	}
}
