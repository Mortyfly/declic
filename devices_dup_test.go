//go:build !windows

package main

import (
	"strings"
	"testing"
	"time"
)

// Des écouteurs USB au nom générique déjà présent (« Périphérique audio USB »)
// doivent quand même déclencher l'automatisation.
func TestDeviceSameNameTriggers(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	_ = app.store.Put(&Shortcut{ID: "usb", Name: "usb", Triggers: []Trigger{{Type: "device_on", Match: "audio USB"}},
		Actions: []Action{act("text", "text", "usb:{{entrée}}")}})
	p.mu.Lock()
	p.DevList = []string{"Clavier", "Périphérique audio USB"}
	p.mu.Unlock()
	app.auto.checkDevices() // premier relevé : rien
	p.mu.Lock()
	p.DevList = []string{"Clavier", "Périphérique audio USB", "Périphérique audio USB"}
	p.mu.Unlock()
	app.auto.checkDevices()
	runs := waitRuns(app, 1)
	if len(runs) != 1 || !strings.Contains(runs[0].Result, "usb:Périphérique audio USB") {
		t.Fatalf("lancement attendu : %+v", runs)
	}
}

// Casque Bluetooth déjà connecté : la connexion d'un autre appareil Bluetooth
// (qui fait réapparaître les sorties audio du casque) ne relance rien ; une
// coupure d'un seul relevé non plus. Seule une vraie reconnexion compte.
func TestBluetoothOnlyChosenDevice(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	_ = app.store.Put(&Shortcut{ID: "gg", Name: "gg", Triggers: []Trigger{{Type: "device_on", Match: "WH-1000XM4"}},
		Actions: []Action{act("text", "text", "gg:{{entrée}}")}})
	set := func(l ...string) {
		p.mu.Lock()
		p.DevList = l
		p.mu.Unlock()
		app.auto.checkDevices()
		waitIdle(app.auto) // un lancement en cours masquerait un lancement en trop
	}
	casque := []string{"Bluetooth : WH-1000XM4", "Casque (WH-1000XM4 Stereo)", "WH-1000XM4 Hands-Free"}
	set("Clavier")
	set(append([]string{"Clavier"}, casque...)...) // connexion : 1 lancement
	set(append([]string{"Clavier", "Bluetooth : Manette"}, casque...)...)
	set(append([]string{"Clavier", "Bluetooth : Souris MX"}, casque...)...)
	set("Clavier", "Bluetooth : Souris MX") // coupure d'un relevé
	set(append([]string{"Clavier", "Bluetooth : Souris MX"}, casque...)...)
	runs := waitRuns(app, 1)
	if len(runs) != 1 {
		t.Fatalf("un seul lancement attendu : %+v", runs)
	}
	set("Clavier")
	set("Clavier")                                 // vraie déconnexion
	set(append([]string{"Clavier"}, casque...)...) // reconnexion
	if runs = waitRuns(app, 2); len(runs) != 2 || !strings.Contains(runs[0].Result+runs[1].Result, "gg:WH-1000XM4") {
		t.Fatalf("reconnexion attendue : %+v", runs)
	}
}

// Cas réels qui ne déclenchaient plus : un casque appairé garde des entrées
// présentes même éteint, et sur certains PC Windows le dit « connecté » en
// permanence. Seule l'apparition de nouvelles entrées compte.
func TestBluetoothPairedNodesAndStickyFlag(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	now := time.Date(2026, 11, 11, 20, 0, 0, 0, time.UTC)
	devClock = func() time.Time { return now }
	t.Cleanup(func() { devClock = time.Now })
	_ = app.store.Put(&Shortcut{ID: "on", Name: "on", Triggers: []Trigger{{Type: "device_on", Match: "WH-1000XM4"}},
		Actions: []Action{act("text", "text", "on:{{entrée}}")}})
	_ = app.store.Put(&Shortcut{ID: "off", Name: "off", Triggers: []Trigger{{Type: "device_off", Match: "WH-1000XM4"}},
		Actions: []Action{act("text", "text", "off:{{entrée}}")}})
	set := func(wait time.Duration, l ...string) {
		now = now.Add(wait)
		p.mu.Lock()
		p.DevList = l
		p.mu.Unlock()
		app.auto.checkDevices()
		waitIdle(app.auto)
	}
	count := func(prefix string) int {
		n := 0
		for _, r := range app.engine.History() {
			if strings.HasPrefix(r.Result, prefix) {
				n++
			}
		}
		return n
	}
	// Éteint : l'appareil appairé et son indicateur « connecté » restent là.
	eteint := []string{"Clavier", "WH-1000XM4", "WH-1000XM4 Avrcp Transport", "Bluetooth : WH-1000XM4"}
	set(0, eteint...)
	set(3*time.Second, eteint...)
	// Connexion, en deux temps comme dans Windows : une seule arrivée.
	set(3*time.Second, append([]string{"Casque (WH-1000XM4 Stereo)"}, eteint...)...)
	allume := append([]string{"Casque (WH-1000XM4 Stereo)", "Casque (WH-1000XM4 Hands-Free)", "Microphone (WH-1000XM4 Hands-Free)"}, eteint...)
	set(3*time.Second, allume...)
	set(3*time.Second, allume...)
	if n := count("on:"); n != 1 {
		t.Fatalf("connexion : %d lancement(s), 1 attendu : %+v", n, app.engine.History())
	}
	// Une heure plus tard, Windows recrée les sorties audio (autre appareil) : rien.
	set(time.Hour, eteint...)
	set(3*time.Second, allume...)
	if count("on:") != 1 || count("off:") != 0 {
		t.Fatalf("coupure d'un relevé prise pour une déconnexion : %+v", app.engine.History())
	}
	// Vraie déconnexion (en deux temps), puis reconnexion aussitôt.
	set(time.Minute, append([]string{"Casque (WH-1000XM4 Stereo)"}, eteint...)...)
	set(3*time.Second, eteint...)
	set(3*time.Second, eteint...)
	set(3*time.Second, eteint...)
	if n := count("off:"); n != 1 {
		t.Fatalf("déconnexion : %d lancement(s), 1 attendu : %+v", n, app.engine.History())
	}
	set(3*time.Second, allume...)
	if n := count("on:"); n != 2 {
		t.Fatalf("reconnexion : %d lancement(s), 2 attendus : %+v", n, app.engine.History())
	}
}
