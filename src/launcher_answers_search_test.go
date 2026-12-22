//go:build !windows

package main

import (
	"testing"
	"time"
)

func TestLauncherAnswersInSearch(t *testing.T) {
	app, p := launcherApp(t)
	l := app.launcher
	c := app.store.Config()
	c.LauncherNoFiles = true
	c.WebKeywords = cleanWebKeywords([]WebKeyword{{Key: "LBC", URL: "leboncoin.fr/recherche?text={q}"}, {Key: "x y", URL: "https://a.fr"}, {Key: "js", URL: "javascript:alert(1)"}})
	if len(c.WebKeywords) != 1 {
		t.Fatalf("mots-clés : %+v", c.WebKeywords)
	}
	_ = app.store.SetConfig(c)
	if it := l.Search("lbc perceuse bosch"); it[0].target != "https://leboncoin.fr/recherche?text=perceuse+bosch" {
		t.Fatalf("mot-clé web : %+v", it[0])
	}
	if it := l.Search("emoji cœur rouge"); it[0].target != "❤️" {
		t.Fatalf("emoji : %+v", it[0])
	}

	old := reminders
	reminders = NewReminders(t.TempDir(), func(Reminder) {})
	defer func() { reminders = old }()
	it := firstOf(l.Search("minuteur 12 pâtes"), "timer")
	if it == nil {
		t.Fatal("minuteur absent")
	}
	if _, err := l.Run(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	if ls := reminders.List(); len(ls) != 1 || ls[0].Title != "pâtes" {
		t.Fatalf("minuteur non programmé : %+v", ls)
	}

	// Texte donné à un raccourci qui pose une question.
	sc := &Shortcut{ID: "note1", Name: "Note rapide", Actions: []Action{A("ask", "prompt", "Note :"), A("clipboard_set", "text", "{{résultat}}")}}
	if err := app.store.Put(sc); err != nil {
		t.Fatal(err)
	}
	it = firstOf(l.Search("note acheter du pain"), "shortcut")
	if it == nil || it.extra != "acheter du pain" {
		t.Fatalf("texte pour le raccourci : %+v", it)
	}
	if _, err := l.Run(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if s, _ := p.ClipboardGet(); s == "acheter du pain" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("la question n'a pas reçu le texte tapé")
}
