//go:build !windows

package main

import (
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

// waitRunning attend que n raccourcis soient en cours.
func waitRunning(t *testing.T, e *Engine, n int) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if len(e.Running()) == n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%d raccourci(s) en cours, %d attendu(s)", len(e.Running()), n)
}

func startRun(app *App, sc *Shortcut) chan RunReport {
	ch := make(chan RunReport, 1)
	go func() { ch <- app.engine.Run(sc, "", "éditeur") }()
	return ch
}

func stopped(t *testing.T, ch chan RunReport) RunReport {
	t.Helper()
	select {
	case r := <-ch:
		if !r.OK || !r.Cancelled || r.Error != "" {
			t.Fatalf("arrêt demandé, compte rendu inattendu : %+v", r)
		}
		if l := strings.Join(r.Log, " "); strings.Contains(l, "context canceled") {
			t.Fatalf("journal illisible : %s", l)
		}
		return r
	case <-time.After(6 * time.Second):
		t.Fatal("le raccourci ne s'est pas arrêté")
	}
	return RunReport{}
}

func TestStopRuns(t *testing.T) {
	app, p := setup(t)
	slow := &Shortcut{ID: "lent", Name: "Lent", Actions: []Action{act("wait", "seconds", "60"), act("notify", "message", "trop tard")}}
	loop := &Shortcut{ID: "boucle", Name: "Boucle", Actions: []Action{act("repeat", "count", "1000"), act("wait", "seconds", "0.05"), act("endrepeat")}}

	a, b := startRun(app, slow), startRun(app, loop)
	waitRunning(t, app.engine, 2)
	if n := app.engine.StopRuns("lent", 0); n != 1 {
		t.Fatalf("arrêtés : %d", n)
	}
	stopped(t, a)
	waitRunning(t, app.engine, 1) // l'autre continue
	app.engine.StopRuns("", 0)
	stopped(t, b)
	waitRunning(t, app.engine, 0)
	for _, e := range p.EventsCopy() {
		if strings.Contains(e, "trop tard") || strings.Contains(e, "échou") {
			t.Fatalf("rien ne doit suivre un arrêt : %q", e)
		}
	}
	if h := app.engine.History(); len(h) != 2 || !h[0].Cancelled {
		t.Fatalf("historique : %+v", h)
	}
	// Une erreur ignorée (« continuer ») ne doit pas avaler l'arrêt.
	slow.Actions[0].OnError = "continue"
	c := startRun(app, slow)
	waitRunning(t, app.engine, 1)
	app.engine.StopRuns("", 0)
	stopped(t, c)
}

func TestStopShortcutStep(t *testing.T) {
	app, _ := setup(t)
	slow := &Shortcut{Name: "Lent", Actions: []Action{act("wait", "seconds", "60")}}
	parent := &Shortcut{Name: "Parent"}
	if err := app.store.Put(slow); err != nil {
		t.Fatal(err)
	}
	parent.Actions = []Action{act("run_shortcut", "shortcut", slow.ID)}
	stop := &Shortcut{Name: "Stop", Actions: []Action{act("stop_shortcut")}}

	// Arrêter le parent arrête le raccourci qu'il a lancé, et « tous les
	// autres » ne s'arrête pas lui-même.
	ch := startRun(app, parent)
	waitRunning(t, app.engine, 1)
	if r := app.engine.Run(stop, "", "éditeur"); !r.OK || r.Cancelled || r.Result != "1" {
		t.Fatalf("étape : %+v", r)
	}
	stopped(t, ch)
	if r := app.engine.Run(stop, "", "éditeur"); r.Result != "0" {
		t.Fatalf("rien à arrêter : %+v", r)
	}
	stop.Actions = []Action{act("stop_shortcut", "shortcut", "inconnu")}
	if r := app.engine.Run(stop, "", "éditeur"); r.OK {
		t.Fatal("un raccourci inconnu doit être signalé")
	}
}

func TestStopFromPhone(t *testing.T) {
	app, _ := setup(t)
	h, tok := app.bridge.routes(), app.store.Config().Token
	sc := &Shortcut{Name: "Lent", Remote: true, Actions: []Action{act("wait", "seconds", "60")}}
	secret := &Shortcut{Name: "Privé", Actions: []Action{act("wait", "seconds", "60")}}
	_ = app.store.Put(sc)
	_ = app.store.Put(secret)
	ch, priv := startRun(app, sc), startRun(app, secret)
	waitRunning(t, app.engine, 2)
	if rr := bridgeReq(t, h, "POST", "/api/run/"+sc.ID+"/stop", "", "", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("sans jeton : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "POST", "/api/run/"+secret.ID+"/stop", tok, "", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("raccourci non partagé : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "POST", "/api/run/"+sc.ID+"/stop", tok, "", nil); rr.Code != 200 {
		t.Fatalf("arrêt : %d", rr.Code)
	}
	stopped(t, ch)
	app.engine.StopRuns("", 0)
	stopped(t, priv)
}

// Une vraie commande : elle s'arrête tout de suite, et un programme qu'elle a
// laissé derrière elle ne bloque pas l'étape.
func TestStopCommand(t *testing.T) {
	app, _ := setup(t)
	old := plat
	plat = newPlatform()
	defer func() { plat = old }()
	sleep, orphan := "sleep 30", "sleep 30 & echo ok"
	if runtime.GOOS == "windows" {
		sleep, orphan = "ping -n 30 127.0.0.1 >nul", "start /b ping -n 30 127.0.0.1 & echo ok"
	}
	sc := &Shortcut{Name: "Commande", Actions: []Action{act("run", "shell", "cmd", "script", sleep)}}
	ch := startRun(app, sc)
	waitRunning(t, app.engine, 1)
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	app.engine.StopRuns("", 0)
	stopped(t, ch)
	if d := time.Since(start); d > 4*time.Second {
		t.Fatalf("arrêt trop long : %v", d)
	}
	sc.Actions = []Action{act("run", "shell", "cmd", "script", orphan, "timeout", "20")}
	start = time.Now()
	if r := app.engine.Run(sc, "", "éditeur"); !r.OK || !strings.Contains(r.Result, "ok") {
		t.Fatalf("commande avec un programme resté ouvert : %+v", r)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("l'étape a attendu le programme resté ouvert : %v", d)
	}
}
