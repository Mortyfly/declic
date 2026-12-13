//go:build !windows

package main

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPowerScheduleCancel(t *testing.T) {
	old := startedAt
	startedAt = time.Now().Add(-time.Minute)
	defer func() { startedAt = old }()
	_, p := setup(t)
	// Le compte à rebours : annuler l'arrête toujours ; un nouvel ordre remplace l'ancien.
	if r := schedulePower("shutdown", 80*time.Millisecond); r != "" {
		t.Fatal(r)
	}
	if r := schedulePower("restart", 80*time.Millisecond); r != "shutdown" {
		t.Fatalf("remplacé : %q", r)
	}
	if op, left := PendingPower(); op != "restart" || left <= 0 {
		t.Fatal(op, left)
	}
	if !cancelPower() || cancelPower() {
		t.Fatal("annulation")
	}
	time.Sleep(150 * time.Millisecond)
	ev := strings.Join(p.EventsCopy(), "|")
	if strings.Contains(ev, "système shutdown") || strings.Contains(ev, "système restart") {
		t.Fatal("ordre exécuté malgré l'annulation :", ev)
	}
	schedulePower("restart", 30*time.Millisecond)
	time.Sleep(120 * time.Millisecond)
	if ev := strings.Join(p.EventsCopy(), "|"); strings.Count(ev, "système restart") != 1 {
		t.Fatal("redémarrage attendu une fois :", ev)
	}
}

func TestPowerRequestFreshness(t *testing.T) {
	old := startedAt
	startedAt = time.Now().Add(-time.Minute)
	defer func() { startedAt = old; cancelPower() }()
	app, _ := setup(t)
	b := &Bridge{app: app}
	req := func(op string, at time.Time) int {
		r := httptest.NewRequest("POST", "/api/power/"+op, nil)
		r.SetPathValue("op", op)
		if !at.IsZero() {
			r.Header.Set("X-Declic-At", strconv.FormatInt(at.UnixMilli(), 10))
		}
		rr := httptest.NewRecorder()
		b.hPower(rr, r)
		return rr.Code
	}
	if c := req("restart", time.Now().Add(-5*time.Minute)); c != 409 {
		t.Fatal("demande ancienne acceptée", c)
	}
	if op, _ := PendingPower(); op != "" {
		t.Fatal("ordre en attente :", op)
	}
	if c := req("shutdown", time.Now()); c != 200 {
		t.Fatal(c)
	}
	h := app.bridge.routes()
	rr := bridgeReq(t, h, "GET", "/api/power/status", app.store.Config().Token, "", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"op":"shutdown"`) {
		t.Fatal("état :", rr.Code, rr.Body)
	}
	if op, _ := PendingPower(); op != "shutdown" {
		t.Fatal(op)
	}
	if c := req("cancel", time.Time{}); c != 200 {
		t.Fatal("annuler", c)
	}
	if op, _ := PendingPower(); op != "" {
		t.Fatal("pas annulé")
	}
	// Juste après le démarrage de Declic : jamais d'arrêt.
	startedAt = time.Now()
	if c := req("restart", time.Now()); c != 409 {
		t.Fatal("arrêt juste après le démarrage", c)
	}
}
