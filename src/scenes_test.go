//go:build !windows

package main

import (
	"strings"
	"testing"
	"time"
)

func TestSceneRestore(t *testing.T) {
	app, p := setup(t)
	old := sceneWait
	sceneWait = 900 * time.Millisecond
	defer func() { sceneWait = old }()
	ed := WindowState{Handle: 1, Process: "Code.exe", Target: `C:\Code\Code.exe`, Title: "projet a - Code", X: 5, Y: 6, W: 700, H: 500, Show: "normal"}
	ed2 := WindowState{Handle: 2, Process: "Code.exe", Target: `C:\Code\Code.exe`, Title: "courrier - Code", X: 900, W: 400, H: 500, Show: "normal"}
	mus := WindowState{Handle: 3, Process: "Spotify.exe", Target: `C:\Spotify.exe`, Title: "Spotify", X: 50, W: 300, H: 300, Show: "min"}
	p.Places = []WindowState{ed, ed2, mus}
	_ = p.SetMasterVolume(25)
	r := run1(t, app, "", act("scene", "op", "save", "name", "Été"))
	if !r.OK || r.Undo != 0 {
		t.Fatalf("%+v", r)
	}
	// Tout bouge, une appli est fermée, une autre arrive.
	m1, m2 := ed, ed2
	m1.X, m1.Show, m2.X = 300, "max", 1
	autre := WindowState{Handle: 9, Process: "Jeu.exe", Target: `C:\Jeu.exe`, Title: "Jeu", Show: "normal"}
	p.Places = []WindowState{autre, m2, m1}
	_ = p.SetMasterVolume(90)
	p.Events = nil
	r = run1(t, app, "", act("scene", "name", "ete", "others", "true"))
	if !r.OK {
		t.Fatal(r.Error)
	}
	if p.Places[1].X != 900 || p.Places[2].X != 5 || p.Places[2].Show != "normal" || p.Places[0].Show != "min" || p.Volume != 25 {
		t.Errorf("%+v volume %d", p.Places, p.Volume)
	}
	if ev := strings.Join(p.Events, "\n"); strings.Count(ev, "Spotify") != 1 {
		t.Errorf("appli rouverte : %s", ev)
	}
	if !strings.Contains(strings.Join(r.Log, "\n"), "Spotify") {
		t.Error("ce qui manque n'est pas signalé")
	}
	if _, _, err := app.engine.Undo(r.RunID); err != nil || p.Places[2].X != 300 || p.Volume != 90 {
		t.Errorf("annulation : %v %+v %d", err, p.Places, p.Volume)
	}
	if again := newSceneStore(app.store.dir).get("Été"); again == nil || len(again.Windows) != 3 {
		t.Errorf("scène relue : %+v", again)
	}
	if r = run1(t, app, "", act("scene", "name", "inconnue")); r.OK {
		t.Error("scène inconnue acceptée")
	}
}
