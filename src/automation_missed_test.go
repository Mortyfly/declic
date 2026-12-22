package main

import (
	"testing"
	"time"
)

func TestLastDue(t *testing.T) {
	now := time.Date(2026, 10, 14, 9, 0, 0, 0, time.Local) // mercredi
	for _, c := range []struct {
		tr   Trigger
		want time.Time
	}{
		{Trigger{Time: "08:30"}, time.Date(2026, 10, 14, 8, 30, 0, 0, time.Local)},
		{Trigger{Time: "9h"}, now},
		{Trigger{Time: "10h"}, time.Date(2026, 10, 13, 10, 0, 0, 0, time.Local)},
		{Trigger{Time: "8h", Days: []int{1}}, time.Date(2026, 10, 12, 8, 0, 0, 0, time.Local)},
		{Trigger{Time: "10h", Days: []int{3}}, time.Date(2026, 10, 7, 10, 0, 0, 0, time.Local)},
	} {
		if at, ok := lastDue(c.tr, now); !ok || !at.Equal(c.want) {
			t.Errorf("%+v : %v, attendu %v", c.tr, at, c.want)
		}
	}
	if _, ok := lastDue(Trigger{Time: "bientôt"}, now); ok {
		t.Error("heure illisible acceptée")
	}
}

func TestMissedTimes(t *testing.T) {
	path := t.TempDir() + "/automatisations.json"
	at := func(d, h, m int) time.Time { return time.Date(2026, 10, d, h, m, 5, 0, time.Local) }
	catch := &Shortcut{ID: "a", Name: "Rattrapée", Triggers: []Trigger{{Type: "time", Time: "08:00", CatchUp: true}}}
	plain := &Shortcut{ID: "b", Name: "Signalée", Triggers: []Trigger{{Type: "time", Time: "08:00"}}}
	paused := &Shortcut{ID: "c", Name: "En pause", Triggers: []Trigger{{Type: "time", Time: "08:00", CatchUp: true, Disabled: true}}}
	list := []*Shortcut{catch, plain, paused}

	m := &missedTimes{path: path}
	if r := m.check(list, at(12, 22, 0)); len(r) != 0 {
		t.Fatal("premier relevé : rien n'est manqué")
	}
	// PC éteint trois jours : une seule fois, relu depuis le disque.
	m = &missedTimes{path: path}
	if r := m.check(list, at(15, 9, 0)); len(r) != 1 || r[0].ID != "a" {
		t.Fatalf("à rattraper : %v", r)
	}
	if got := m.missedAt(plain, 0, 0); got != at(15, 8, 0).Truncate(time.Minute).UnixMilli() {
		t.Fatalf("manquée signalée : %d", got)
	}
	if m.missedAt(catch, 0, 0) != 0 || m.missedAt(paused, 0, 0) != 0 {
		t.Fatal("signalée à tort")
	}
	if r := m.check(list, at(15, 9, 1)); len(r) != 0 {
		t.Fatal("rattrapée deux fois")
	}
	// Redémarrage juste après : toujours signalée, pas relancée.
	m = &missedTimes{path: path}
	if r := m.check(list, at(15, 9, 5)); len(r) != 0 || m.missedAt(plain, 0, 0) == 0 {
		t.Fatal("après redémarrage")
	}
	// Lancée à la main depuis : plus rien à signaler.
	if m.missedAt(plain, 0, at(15, 9, 6).UnixMilli()) != 0 || m.missedAt(plain, 0, 0) != 0 {
		t.Fatal("encore signalée après un lancement")
	}
	// À l'heure (PC allumé) : checkTime s'en charge, pas de doublon, même si
	// Declic s'arrête aussitôt après.
	m.check(list, at(16, 7, 59))
	if r := m.check(list, at(16, 8, 0)); len(r) != 0 {
		t.Fatal("lancée en double à l'heure prévue")
	}
	m = &missedTimes{path: path}
	if r := m.check(list, at(16, 8, 3)); len(r) != 0 || m.missedAt(plain, 0, 0) != 0 {
		t.Fatal("en double après un arrêt")
	}
	// Réglée après l'heure prévue : pas manquée.
	m.check(list, at(16, 9, 0))
	late := &Shortcut{ID: "d", UpdatedAt: at(16, 9, 30).UnixMilli(), Triggers: []Trigger{{Type: "time", Time: "09:10", CatchUp: true}}}
	if r := m.check([]*Shortcut{late}, at(16, 9, 31)); len(r) != 0 {
		t.Fatal("réglée après l'heure")
	}
}
