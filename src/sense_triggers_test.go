//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitRuns(app *App, n int) []RunReport {
	for i := 0; i < 100; i++ {
		if h := app.engine.History(); len(h) >= n {
			time.Sleep(50 * time.Millisecond)
			return app.engine.History()
		}
		time.Sleep(20 * time.Millisecond)
	}
	return app.engine.History()
}

func TestSensorTriggers(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	mk := func(id string, tr Trigger) {
		_ = app.store.Put(&Shortcut{ID: id, Name: id, Triggers: []Trigger{tr}, Actions: []Action{act("text", "text", id+":{{entrée}}")}})
	}
	mk("casque", Trigger{Type: "device_on", Match: "airpods"})
	mk("parti", Trigger{Type: "device_off", Match: "AirPods"})
	mk("vide", Trigger{Type: "device_on"}) // sans nom : jamais lancé
	mk("batt", Trigger{Type: "battery_low", Level: 20})
	mk("secteur", Trigger{Type: "power_ac"})
	mk("verrou", Trigger{Type: "lock"})
	mk("ecran", Trigger{Type: "display_on"})
	mk("absent", Trigger{Type: "idle", Level: 1})
	mk("bureau", Trigger{Type: "wifi_on", Match: "Bureau"})

	p.State = SenseState{AC: 0, Battery: 25, Monitors: 1}
	p.DevList = []string{"Souris USB"}
	p.SSID = "Maison"
	a := app.auto
	a.checkSense()
	a.checkDevices()
	a.checkWifi() // premiers relevés : rien

	p.mu.Lock()
	p.State = SenseState{AC: 0, Battery: 19, Monitors: 2, Locked: true, IdleSec: 90}
	p.DevList = []string{"Souris USB", "Bluetooth : AirPods Pro de Alex", "Casque (AirPods Pro de Alex Stereo)"}
	p.SSID = "Bureau-5G"
	p.mu.Unlock()
	a.checkSense()
	a.checkDevices()
	a.checkWifi()
	runs := waitRuns(app, 6)
	var got []string
	for _, r := range runs {
		got = append(got, r.Result)
	}
	j := strings.Join(got, "|")
	for _, want := range []string{"casque:AirPods Pro de Alex", "batt:19", "verrou:", "ecran:2", "absent:1", "bureau:Bureau-5G"} {
		if !strings.Contains(j, want) {
			t.Errorf("manque %q dans %q", want, got)
		}
	}
	if strings.Count(j, "casque:") != 1 || strings.Contains(j, "vide:") || strings.Contains(j, "secteur:") {
		t.Fatalf("lancements en trop : %q", got)
	}
	// inactivité : une seule fois par absence ; débranchement de l'appareil
	n := len(app.engine.History())
	p.mu.Lock()
	p.State.IdleSec = 200
	p.State.AC = 1
	p.DevList = []string{"Souris USB"}
	p.mu.Unlock()
	a.checkSense()
	a.checkDevices()
	a.checkDevices() // départ confirmé au deuxième relevé (anti-rebond)
	runs = waitRuns(app, n+2)
	j = ""
	for _, r := range runs[:len(runs)-n] {
		j += r.Result + "|"
	}
	if !strings.Contains(j, "secteur:") || !strings.Contains(j, "parti:AirPods") || strings.Contains(j, "absent:") {
		t.Fatalf("%q", j)
	}
	waitIdle(a) // fin des lancements avant le test suivant
}

func TestFolderAndClipboardTriggers(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "ancien.pdf"), []byte("x"), 0o644)
	_ = app.store.Put(&Shortcut{ID: "pdf", Name: "pdf", Triggers: []Trigger{{Type: "folder_file", Folder: dir, Match: "*.pdf"}},
		Actions: []Action{act("text", "text", "pdf:{{entrée}}")}})
	_ = app.store.Put(&Shortcut{ID: "lien", Name: "lien", Triggers: []Trigger{{Type: "clipboard", Op: "link"}},
		Actions: []Action{act("url_clean", "text", "{{entrée}}"), act("clipboard_set", "text", "{{résultat}}")}})
	a := app.auto
	a.checkFolders()
	a.checkClipboard()
	// nouveau PDF en cours d'écriture, puis terminé ; un .crdownload ignoré
	_ = os.WriteFile(filepath.Join(dir, "facture.pdf"), []byte("abc"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "x.pdf.crdownload"), []byte("abc"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "photo.jpg"), []byte("abc"), 0o644)
	a.checkFolders() // repéré
	a.checkFolders() // taille stable : lancé
	_ = p.ClipboardSet("vu ici https://youtu.be/x?si=abc")
	a.checkClipboard()
	runs := waitRuns(app, 2)
	time.Sleep(200 * time.Millisecond)
	a.checkClipboard() // le lien nettoyé, recopié par le raccourci, ne relance rien
	time.Sleep(200 * time.Millisecond)
	runs = app.engine.History()
	var got []string
	for _, r := range runs {
		got = append(got, r.Name+"="+r.Result)
	}
	if len(runs) != 2 || !strings.Contains(strings.Join(got, "|"), "facture.pdf") {
		t.Fatalf("%q", got)
	}
	if c, _ := p.ClipboardGet(); c != "vu ici https://youtu.be/x" {
		t.Fatal(c)
	}
	waitIdle(a)
}

func waitIdle(a *Automations) {
	for i := 0; i < 200; i++ {
		s := a.sense()
		s.mu.Lock()
		n := len(s.busy)
		s.mu.Unlock()
		if n == 0 {
			time.Sleep(20 * time.Millisecond)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
