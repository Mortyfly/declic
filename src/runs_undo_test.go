//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readAll(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func TestUndoRun(t *testing.T) {
	app, p := setup(t)
	dir := t.TempDir()
	note, extra := filepath.Join(dir, "note.txt"), filepath.Join(dir, "autre.txt")
	_ = os.WriteFile(note, []byte("avant"), 0o644)
	_ = p.ClipboardSet("ancien")
	_ = p.SetMasterVolume(33)
	p.Places = []WindowState{{Handle: 7, X: 10, W: 100, H: 100, Show: "normal"}}
	r := run1(t, app, "",
		act("clipboard_set", "text", "nouveau"),
		act("volume", "mode", "set", "level", "80"),
		act("file_append", "path", note, "text", "après"),
		act("file_append", "path", extra, "text", "créé"),
		act("mkdir", "path", filepath.Join(dir, "sous")),
		act("file_copy", "paths", note, "dest", filepath.Join(dir, "sous"), "mode", "move"),
		act("file_rename", "path", filepath.Join(dir, "sous", "note.txt"), "name", "b.txt"),
		act("notify", "title", "x"),
		act("keys", "combo", "ctrl+s"),
	)
	if !r.OK || r.Undo != 7 {
		t.Fatalf("%+v", r)
	}
	if u := app.engine.Undos(); len(u) != 1 || len(u[0].Kept) != 1 {
		t.Fatalf("annulables : %+v", u)
	}
	if _, n, err := app.engine.Undo(r.RunID); err != nil || n != 7 {
		t.Fatalf("annulation : %d %v", n, err)
	}
	if c, _ := p.ClipboardGet(); c != "ancien" || p.Volume != 33 || readAll(t, note) != "avant" {
		t.Fatalf("état : %q %d %q", c, p.Volume, readAll(t, note))
	}
	for _, x := range []string{extra, filepath.Join(dir, "sous")} {
		if _, err := os.Stat(x); err == nil {
			t.Errorf("%s est resté", x)
		}
	}
	if _, _, err := app.engine.Undo(0); err == nil {
		t.Error("annulé deux fois")
	}

	// Un fichier modifié depuis n'est pas touché.
	r = run1(t, app, "", act("file_append", "path", note, "text", "encore"))
	_ = os.WriteFile(note, []byte("travail fait entre-temps"), 0o644)
	if _, _, err := app.engine.Undo(r.RunID); err == nil || readAll(t, note) != "travail fait entre-temps" {
		t.Errorf("un fichier modifié a été écrasé : %v", err)
	}
	// Un mot de passe copié n'est jamais gardé.
	_ = p.ClipboardSetSecret("secret")
	if r = run1(t, app, "", act("clipboard_set", "text", "x")); r.Undo != 0 {
		t.Error("mot de passe gardé pour l'annulation")
	}
}

func TestDryRun(t *testing.T) {
	app, p := setup(t)
	out := filepath.Join(t.TempDir(), "sortie.txt")
	p.Events = nil
	sc := &Shortcut{ID: "d", Name: "D", Actions: []Action{
		act("ask", "prompt", "Nom ?", "default", "Lou", "saveAs", "nom"),
		act("file_append", "path", out, "text", "Bonjour {{nom}}"),
		act("wait", "seconds", "3600"),
		act("repeat", "count", "40"), act("keys", "combo", "ctrl+s"), act("endrepeat"),
		act("repeat_while", "value", "1", "op", "notempty"), act("system", "command", "shutdown"), act("endrepeat"),
		act("menu", "prompt", "?"), act("menu_case", "label", "Un"), act("set_var", "name", "garde", "value", "1", "keep", "true"), act("menu_case", "label", "Deux"), act("endmenu"),
		act("file_read", "path", out),
		act("text", "text", "fin {{nom}}"),
	}}
	r := app.engine.DryRun(sc, "")
	log := strings.Join(r.Log, "\n")
	if !r.OK || !r.Dry || r.Result != "fin Lou" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(out); err == nil || len(p.Events) != 0 {
		t.Fatalf("l'essai à blanc a agi : %v", p.Events)
	}
	for _, want := range []string{"Lou", "ferait : " + out, "35 autres tours", "Menu — « Un »", "pas vérifiable à blanc"} {
		if !strings.Contains(log, want) {
			t.Errorf("%q absent du journal :\n%s", want, log)
		}
	}
	if v, ok := globals.Get("garde"); ok {
		t.Errorf("variable gardée pendant l'essai : %q", v)
	}
	if len(app.engine.History()) != 0 {
		t.Error("l'essai à blanc ne va pas dans l'historique")
	}
}
