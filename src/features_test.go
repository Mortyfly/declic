//go:build !windows

package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition jamais remplie")
}

func runsOf(app *App, name string) int {
	n := 0
	for _, r := range app.engine.History() {
		if r.Name == name {
			n++
		}
	}
	return n
}

func TestAutomationsProcesses(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	on := &Shortcut{ID: "on", Name: "Session", Triggers: []Trigger{{Type: "app_start", Process: "VALORANT-Win64-Shipping"}},
		Actions: []Action{act("text", "text", "lancé par {{entrée}}")}}
	off := &Shortcut{ID: "off", Name: "Fin", Triggers: []Trigger{{Type: "app_stop", Process: "valorant-win64-shipping.exe"}},
		Actions: []Action{act("text", "text", "x")}}
	dis := &Shortcut{ID: "dis", Name: "Désactivé", Triggers: []Trigger{{Type: "app_start", Process: "valorant-win64-shipping.exe", Disabled: true}}}
	for _, sc := range []*Shortcut{on, off, dis} {
		_ = app.store.Put(sc)
	}
	p.Procs = map[string]bool{"explorer.exe": true}
	app.auto.checkProcesses() // premier relevé : rien
	if runsOf(app, "Session") != 0 {
		t.Fatal("déclenché au premier relevé")
	}
	p.Procs = map[string]bool{"explorer.exe": true, "valorant-win64-shipping.exe": true}
	app.auto.checkProcesses()
	waitFor(t, func() bool { return runsOf(app, "Session") == 1 })
	if r := app.engine.History()[0]; r.Result != "lancé par valorant-win64-shipping.exe" || r.Source != "automatisation" {
		t.Fatalf("%+v", r)
	}
	app.auto.checkProcesses() // rien de neuf
	p.Procs = map[string]bool{"explorer.exe": true}
	app.auto.checkProcesses()
	waitFor(t, func() bool { return runsOf(app, "Fin") == 1 })
	time.Sleep(50 * time.Millisecond)
	if runsOf(app, "Session") != 1 || runsOf(app, "Désactivé") != 0 {
		t.Fatal("déclenchements en trop")
	}
}

func TestAutomationsTime(t *testing.T) {
	app, _ := setup(t)
	app.auto = NewAutomations(app)
	mon := time.Date(2026, 10, 12, 23, 0, 20, 0, time.Local) // lundi
	sc := &Shortcut{ID: "t", Name: "Soir", Triggers: []Trigger{{Type: "time", Time: "23h", Days: []int{1, 2}}}, Actions: []Action{act("text", "text", "x")}}
	_ = app.store.Put(sc)
	app.auto.checkTime(mon)
	app.auto.checkTime(mon.Add(30 * time.Second)) // même minute : une seule fois
	waitFor(t, func() bool { return runsOf(app, "Soir") == 1 })
	app.auto.checkTime(mon.Add(4 * 24 * time.Hour)) // vendredi : non
	app.auto.checkTime(mon.Add(time.Minute))        // 23:01 : non
	time.Sleep(60 * time.Millisecond)
	if runsOf(app, "Soir") != 1 {
		t.Fatalf("%d lancements", runsOf(app, "Soir"))
	}
	for in, want := range map[string]string{"8:5": "08:05", "08h30": "08:30", "23h": "23:00", "25:00": "", "abc": ""} {
		if got := normalizeHM(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}

func TestClipHistory(t *testing.T) {
	app, p := setup(t)
	h := NewClipHistory(app)
	h.lastSeq = p.ClipboardSeq()
	_ = p.ClipboardSet("un")
	h.poll()
	_ = p.ClipboardSet("deux")
	h.poll()
	_ = p.ClipboardSet("un") // remonte en tête, pas de doublon
	h.poll()
	p.Sensitive = true
	_ = p.ClipboardSet("mot de passe")
	h.poll()
	p.Sensitive = false
	l := h.List()
	if len(l) != 2 || l[0].Text != "un" || l[1].Text != "deux" {
		t.Fatalf("%+v", l)
	}
	h.SetPinned(l[1].ID, true)
	h.Clear()
	if l := h.List(); len(l) != 1 || l[0].Text != "deux" || !l[0].Pinned {
		t.Fatalf("après effacement : %+v", l)
	}
	h.save()
	h2 := NewClipHistory(app)
	if len(h2.List()) != 1 {
		t.Fatal("historique non sauvegardé")
	}
	// limite
	c := app.store.Config()
	c.ClipMax = 10
	_ = app.store.SetConfig(c)
	for i := 0; i < 30; i++ {
		h.Add(strings.Repeat("x", i+1))
	}
	if n := len(h.List()); n != 11 { // 10 + l'épinglé
		t.Fatalf("%d éléments", n)
	}
}

func TestSorter(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	c := app.store.Config()
	c.SortFolders = []SortFolder{{ID: "downloads", Name: "Téléchargements", Dir: dir, Rules: defaultSortRules()}}
	_ = app.store.SetConfig(c)
	old := time.Now().Add(-time.Hour)
	mk := func(name string, age time.Time) {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(name), 0o644)
		_ = os.Chtimes(p, age, age)
	}
	mk("Facture.PDF", old)
	mk("photo.jpg", old)
	mk("en-cours.zip.crdownload", old)
	mk("inconnu.xyz", old)
	mk("recent.png", time.Now())
	mk("desktop.ini", old)
	_ = os.Mkdir(filepath.Join(dir, "Depuis l'iPhone"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "Documents", "x"), nil, 0o644) // ignoré (dossier absent)
	mk("Documents-collision.pdf", old)
	_ = os.MkdirAll(filepath.Join(dir, "Documents"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "Documents", "Facture.PDF"), []byte("déjà là"), 0o644)

	s := NewSorter(app)
	n, err := s.Run("downloads", false)
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	for _, f := range []string{"Documents/Facture (2).PDF", "Images/photo.jpg", "Documents/Documents-collision.pdf", "recent.png", "inconnu.xyz", "en-cours.zip.crdownload", "desktop.ini", "Documents/Facture.PDF"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("manque %s", f)
		}
	}
	if n, _ := s.Run("downloads", true); n != 1 { // forcé : le récent passe
		t.Fatalf("forcé : %d", n)
	}
	if n, err := s.Undo("downloads"); n != 1 || err != nil {
		t.Fatalf("annulation 1 : %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "recent.png")); err != nil {
		t.Fatal("recent.png pas remis en place")
	}
	if n, _ := s.Undo("downloads"); n != 3 {
		t.Fatalf("annulation 2 : %d", n)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "Facture.PDF"))
	if string(b) != "Facture.PDF" {
		t.Fatal("mauvais fichier restauré")
	}
	if _, err := s.Undo("downloads"); err == nil {
		t.Fatal("rien à annuler attendu")
	}
}

func TestNewActions(t *testing.T) {
	app, p := setup(t)
	app.sorter = NewSorter(app)
	app.engine.sorter = app.sorter
	tmp := t.TempDir()
	p.Folders = map[string]string{"pictures": tmp, "documents": tmp, "downloads": tmp}

	note := filepath.Join(tmp, "notes", "n.txt")
	sc := &Shortcut{ID: "a", Name: "Actions", Actions: []Action{
		act("screenshot", "mode", "zone"),
		act("text", "text", "{{résultat}}", "saveAs", "capture"),
		act("ocr", "source", "zone"),
		act("file_append", "path", "{{documents}}/notes/n.txt", "text", "ligne 1 {{résultat}}"),
		act("file_append", "path", "{{documents}}/notes/n.txt", "text", "ligne 2"),
		act("file_read", "path", note),
		act("choose", "prompt", "?", "items", "rouge\nvert\n\n"),
		act("url_encode", "text", "café & croissant"),
		act("paste_text", "text", "signature", "restore", "false"),
	}}
	p.Choice = "vert"
	r := app.engine.Run(sc, "", "test")
	if !r.OK {
		t.Fatal(r.Error, r.Log)
	}
	if r.Result != "caf%C3%A9+%26+croissant" {
		t.Fatalf("%q", r.Result)
	}
	b, _ := os.ReadFile(note)
	if string(b) != "ligne 1 texte reconnu\r\nligne 2" {
		t.Fatalf("fichier %q", b)
	}
	shots, _ := filepath.Glob(filepath.Join(tmp, "Captures Declic", "Capture *.png"))
	if len(shots) != 1 {
		t.Fatalf("captures : %v", shots)
	}
	if got, _ := p.ClipboardGet(); got != "signature" {
		t.Fatalf("collé %q", got)
	}
	// annulation du choix = arrêt propre
	p.Choice = ""
	r = app.engine.Run(&Shortcut{ID: "c", Name: "C", Actions: []Action{act("choose", "items", "a\nb"), act("text", "text", "jamais")}}, "", "test")
	if !r.OK || !r.Stopped {
		t.Fatalf("%+v", r)
	}
	// l'entrée iPhone remplace le choix
	r = app.engine.Run(&Shortcut{ID: "c", Name: "C", Actions: []Action{act("choose", "items", "a\nb")}}, "b", "iPhone")
	if r.Result != "b" {
		t.Fatalf("%+v", r)
	}
}

func TestTemplatesValid(t *testing.T) {
	app, _ := setup(t)
	keys := map[string]bool{}
	for _, tp := range templates {
		if keys[tp.Key] {
			t.Errorf("clé en double %s", tp.Key)
		}
		keys[tp.Key] = true
		if _, ok := glyphCode(tp.Glyph); !ok {
			t.Errorf("%s : icône %s", tp.Key, tp.Glyph)
		}
		for _, a := range tp.Shortcut.Actions {
			d, ok := catalogByType[a.Type]
			if !ok {
				t.Errorf("%s : action %s", tp.Key, a.Type)
				continue
			}
			for k := range a.Params {
				found := k == "saveAs" && d.Produces
				for _, f := range d.Fields {
					if f.Key == k {
						found = true
					}
				}
				if !found {
					t.Errorf("%s : paramètre %s inconnu pour %s", tp.Key, k, a.Type)
				}
			}
		}
		for _, tr := range tp.Shortcut.Triggers {
			if _, ok := triggerLabels[tr.Type]; !ok {
				t.Errorf("%s : déclencheur %s", tp.Key, tr.Type)
			}
		}
		if _, err := parseFlow(tp.Shortcut.Actions); err != nil {
			t.Errorf("%s : structure invalide : %v", tp.Key, err)
		}
		sc := templateShortcut(tp)
		if err := app.store.Put(sc); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFailureNotification(t *testing.T) {
	app, p := setup(t)
	sc := &Shortcut{ID: "f", Name: "Cassé", Actions: []Action{act("keys", "combo", "ctrl+nimporte")}}
	app.engine.Run(sc, "", "éditeur")
	app.engine.Run(sc, "", "icône")
	n := 0
	for _, e := range p.EventsCopy() {
		if strings.Contains(e, "Échec : Cassé") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d notifications d'échec (attendu 1, pas depuis l'éditeur)", n)
	}
}

func TestDIB(t *testing.T) {
	// 2×2, 24 bits, de bas en haut : rouge, vert / bleu, blanc
	w, h := 2, 2
	stride := 8
	b := make([]byte, 40+stride*h)
	le := binary.LittleEndian
	le.PutUint32(b[0:], 40)
	le.PutUint32(b[4:], uint32(w))
	le.PutUint32(b[8:], uint32(h))
	le.PutUint16(b[12:], 1)
	le.PutUint16(b[14:], 24)
	// ligne du bas (y=1) en premier : bleu, blanc
	copy(b[40:], []byte{255, 0, 0, 255, 255, 255})
	// ligne du haut (y=0) : rouge, vert
	copy(b[40+stride:], []byte{0, 0, 255, 0, 255, 0})
	out, err := dibToPNG(b)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	check := func(x, y int, r0, g0, b0 uint32) {
		r, g, bb, a := img.At(x, y).RGBA()
		if r>>8 != r0 || g>>8 != g0 || bb>>8 != b0 || a>>8 != 255 {
			t.Errorf("(%d,%d) = %d %d %d %d", x, y, r>>8, g>>8, bb>>8, a>>8)
		}
	}
	check(0, 0, 255, 0, 0)
	check(1, 0, 0, 255, 0)
	check(0, 1, 0, 0, 255)
	check(1, 1, 255, 255, 255)
	if _, err := dibToPNG([]byte{1, 2, 3}); err == nil {
		t.Fatal("erreur attendue")
	}
}

func TestExeWarning(t *testing.T) {
	if exeWarning(`C:\Users\m\Documents\Declic\Declic.exe`) != "" {
		t.Fatal("faux positif")
	}
	if exeWarning(filepath.Join(os.TempDir(), "Temp1_Declic.zip", "Declic.exe")) == "" {
		t.Fatal("dossier temporaire non détecté")
	}
	if exeWarning(`C:\Users\m\Downloads\Declic\Declic.exe`) == "" {
		t.Fatal("Téléchargements non détecté")
	}
}

func TestSortFoldersRules(t *testing.T) {
	app, _ := setup(t)
	dir, other := t.TempDir(), t.TempDir()
	old := time.Date(2024, 3, 9, 12, 0, 0, 0, time.Local)
	mk := func(name string, size int, at time.Time) {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, make([]byte, size), 0o644)
		_ = os.Chtimes(p, at, at)
	}
	mk("Capture 1.png", 10, old)
	mk("photo.jpg", 10, old)
	mk("gros.iso", 2<<20, time.Now().Add(-time.Hour))
	mk("vieux.txt", 10, old)
	mk("recent.txt", 10, time.Now().Add(-time.Hour))
	f := SortFolder{ID: "a", Name: "Bureau", Dir: dir, When: "manual", Rules: []SortRule{
		{Folder: "Captures/{{année}}/{{mois}}", Name: "capture"},
		{Folder: other, Exts: []string{"jpg"}},
		{Folder: "Gros", MinMB: 1},
		{Folder: "Anciens/{{année}}", OlderDays: 30},
		{Folder: "Rien"}, // sans condition : ne range rien
	}}
	list, _ := cleanSortFolders([]SortFolder{f, {Name: "x", Rules: []SortRule{{Folder: "../evil", Exts: []string{"txt"}}}}})
	c := app.store.Config()
	c.SortFolders = list
	_ = app.store.SetConfig(c)
	s := NewSorter(app)
	plan, err := s.Plan(list[0], false)
	if err != nil || len(plan) != 4 {
		t.Fatalf("aperçu : %v %v", plan, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "photo.jpg")); err != nil {
		t.Fatal("l'aperçu ne doit rien déplacer")
	}
	if n, err := s.Run("a", false); n != 4 || err != nil {
		t.Fatalf("rangement : %d %v", n, err)
	}
	for _, p := range []string{filepath.Join(dir, "Captures", "2024", "03", "Capture 1.png"), filepath.Join(other, "photo.jpg"),
		filepath.Join(dir, "Gros", "gros.iso"), filepath.Join(dir, "Anciens", "2024", "vieux.txt"), filepath.Join(dir, "recent.txt")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("manque %s", p)
		}
	}
	// Une destination qui remonte hors du dossier est refusée.
	if plan, _ := s.Plan(list[1], true); len(plan) != 0 {
		t.Fatalf("« ../ » accepté : %v", plan)
	}
	if n, _ := s.Undo("a"); n != 4 {
		t.Fatalf("annulation : %d", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "photo.jpg")); err != nil {
		t.Fatal("photo.jpg pas revenue")
	}
}

func TestSortMigration(t *testing.T) {
	c := Config{SortEnabled: true, SortDir: "/x", SortRules: []SortRule{{Folder: "Images", Exts: []string{"png"}}}}
	migrateSortFolders(&c)
	if len(c.SortFolders) != 1 || c.SortFolders[0].When != "arrival" || c.SortFolders[0].Dir != "/x" || c.SortFolders[0].ID != "downloads" {
		t.Fatalf("migration : %+v", c.SortFolders)
	}
	c.SortFolders = []SortFolder{}
	migrateSortFolders(&c)
	if len(c.SortFolders) != 0 {
		t.Fatal("une liste vidée ne doit pas revenir")
	}
}

func TestCatchUpRuns(t *testing.T) {
	app, _ := setup(t)
	app.auto = NewAutomations(app)
	app.auto.missed.delay = 0
	sc := &Shortcut{ID: "s", Name: "Sauvegarde", Triggers: []Trigger{{Type: "time", Time: "03:00", CatchUp: true}, {Type: "time", Time: "04:00", CatchUp: true}}, Actions: []Action{act("text", "text", "x")}}
	if err := app.store.Put(sc); err != nil {
		t.Fatal(err)
	}
	day := time.Now().AddDate(0, 0, 2)
	at := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, time.Local)
	app.auto.catchUp(at.Add(-24 * time.Hour))
	app.auto.catchUp(at)
	app.auto.catchUp(at.Add(10 * time.Second))
	waitFor(t, func() bool { return runsOf(app, "Sauvegarde") == 1 })
	time.Sleep(60 * time.Millisecond)
	if n := runsOf(app, "Sauvegarde"); n != 1 {
		t.Fatalf("%d lancements", n)
	}
}
