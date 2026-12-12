//go:build !windows

package main

import (
	"strings"
	"testing"
	"time"
)

func TestLauncherLearnsContext(t *testing.T) {
	app, p := setup(t)
	p.mu.Lock()
	p.AppList = []AppEntry{
		{Name: "Photoshop", Target: `C:\Apps\Photoshop.lnk`},
		{Name: "Photos", Target: `C:\Apps\Photos.lnk`},
		{Name: "Spotify", Target: `C:\Apps\Spotify.lnk`},
	}
	p.mu.Unlock()
	app.launcher = NewLauncher(app)
	l := app.launcher
	l.refreshApps()
	now := time.Date(2026, 11, 13, 9, 30, 0, 0, time.Local)
	learnClock = func() time.Time { return now }
	t.Cleanup(func() { learnClock = time.Now })
	run := func(active, q, title string) {
		p.mu.Lock()
		p.Active = active
		p.mu.Unlock()
		l.Opened()
		for _, it := range l.Search(q) {
			if it.Title == title {
				if _, err := l.Run(it.ID, "open"); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("%q introuvable pour %q", title, q)
	}
	first := func(active, q string) string {
		p.mu.Lock()
		p.Active = active
		p.mu.Unlock()
		l.Opened()
		res := l.Search(q)
		if len(res) == 0 {
			return ""
		}
		return res[0].Title
	}
	// Sans habitude, « pho » : Photos et Photoshop se valent ; on apprend
	// Photoshop depuis l'Explorateur, Photos depuis le navigateur.
	for i := 0; i < 4; i++ {
		run("explorer.exe", "pho", "Photoshop")
		run("chrome.exe", "pho", "Photos")
	}
	if got := first("explorer.exe", "pho"); got != "Photoshop" {
		t.Fatalf("depuis l'Explorateur : %s en premier", got)
	}
	if got := first("chrome.exe", "pho"); got != "Photos" {
		t.Fatalf("depuis le navigateur : %s en premier", got)
	}
	// L'habitude ne passe pas devant une correspondance exacte du texte.
	if got := first("explorer.exe", "spotify"); got != "Spotify" {
		t.Fatalf("texte exact : %s en premier", got)
	}
	// Suggestions de la recherche vide, selon l'appli active.
	sug := func(active string) []string {
		p.mu.Lock()
		p.Active = active
		p.mu.Unlock()
		l.Opened()
		var out []string
		for _, it := range l.Suggestions(10) {
			out = append(out, it.Title)
		}
		return out
	}
	if s := sug("explorer.exe"); len(s) < 2 || s[0] != "Photoshop" {
		t.Fatalf("suggestions dans l'Explorateur : %v", s)
	}
	if s := sug("chrome.exe"); len(s) < 2 || s[0] != "Photos" {
		t.Fatalf("suggestions dans le navigateur : %v", s)
	}
	// Une vieille habitude s'efface : trois mois plus tard, une appli lancée
	// cette semaine passe devant malgré moins de lancements.
	now = now.Add(90 * 24 * time.Hour)
	run("", "spot", "Spotify")
	run("", "spot", "Spotify")
	if s := sug(""); len(s) == 0 || s[0] != "Spotify" {
		t.Fatalf("habitude ancienne : %v", s)
	}
	// Un raccourci lancé depuis la grille du mini-lanceur compte aussi.
	sc := app.store.List()[0]
	l.noteUse("sc:" + sc.ID)
	l.noteUse("sc:" + sc.ID)
	l.noteUse("sc:" + sc.ID)
	found := false
	for _, it := range l.Suggestions(10) {
		found = found || (it.Kind == "shortcut" && it.Title == sc.Name)
	}
	if !found {
		t.Fatal("raccourci absent des suggestions")
	}
	// Relu depuis le disque.
	l2 := NewLauncher(app)
	if u := l2.use["app:"+strings.ToLower(`C:\Apps\Photoshop.lnk`)]; u.Apps["explorer.exe"] != 4 || len(u.Hours) != hourBuckets {
		t.Fatalf("relecture : %+v", u)
	}
}
