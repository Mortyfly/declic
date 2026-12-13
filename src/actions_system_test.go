//go:build !windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// run exécute des étapes et renvoie le rapport.
func runSteps(t *testing.T, app *App, steps ...Action) RunReport {
	t.Helper()
	return app.engine.Run(&Shortcut{ID: "t-" + randomHex(3), Name: "test", Actions: steps}, "", "test")
}

func TestSystemTextAndLogic(t *testing.T) {
	app, p := setup(t)
	for _, c := range []struct {
		name string
		step Action
		want string
	}{
		{"regex première", act("regex", "text", "Facture du 12/03/2026, payée le 20/03/2026", "pattern", `\d{2}/\d{2}/\d{4}`), "12/03/2026"},
		{"regex toutes", act("regex", "text", "a1 b22 c333", "pattern", `\d+`, "what", "all"), "1\n22\n333"},
		{"regex groupe", act("regex", "text", "Total : 42,50 €", "pattern", `Total : ([\d,]+)`, "what", "group", "group", "1"), "42,50"},
		{"regex test", act("regex", "text", "Bonjour", "pattern", `(?i)bon`, "what", "test"), "oui"},
		{"base64", act("encode", "text", "Déclic", "mode", "base64"), "RMOpY2xpYw=="},
		{"débase64", act("encode", "text", "RMOpY2xpYw==", "mode", "unbase64"), "Déclic"},
		{"sha256", act("encode", "text", "abc", "mode", "sha256"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{"md5", act("encode", "text", "abc", "mode", "md5"), "900150983cd24fb0d6963f7d28e17f72"},
		{"html", act("encode", "text", "<b>&</b>", "mode", "html"), "&lt;b&gt;&amp;&lt;/b&gt;"},
		{"hex", act("encode", "text", "Az", "mode", "hex"), "417a"},
		{"lecture", act("media_info", "what", "both"), "Artiste – Titre simulé"},
		{"appli ouverte", act("app_running", "process", "notepad"), "non"},
		{"fenêtres", act("window_list", "process", "chrome"), "chrome — Declic - GitHub - Navigateur"},
		{"couleur", act("pixel_color"), "#1E90FF"},
		{"souris position", act("mouse", "op", "pos"), "640,360"},
	} {
		r := runSteps(t, app, c.step)
		if !r.OK || r.Result != c.want {
			t.Errorf("%s : %q (ok=%v %s), attendu %q", c.name, r.Result, r.OK, r.Error, c.want)
		}
	}
	if r := runSteps(t, app, act("encode", "mode", "uuid")); len(r.Result) != 36 || r.Result[14] != '4' {
		t.Errorf("uuid : %q", r.Result)
	}
	if r := runSteps(t, app, act("regex", "text", "x", "pattern", "(")); r.OK {
		t.Error("motif invalide accepté")
	}
	// Oui / non : « Non » arrête par défaut, ou donne « non ».
	p.Choice = "Non"
	if r := runSteps(t, app, act("confirm", "prompt", "Sûr ?"), act("text", "text", "suite")); !r.Stopped || r.Result == "suite" {
		t.Errorf("confirm non : %+v", r)
	}
	if r := runSteps(t, app, act("confirm", "prompt", "Sûr ?", "stop", "false")); r.Result != "non" {
		t.Errorf("confirm non sans arrêt : %+v", r)
	}
	p.Choice = "Oui"
	if r := runSteps(t, app, act("confirm", "prompt", "Sûr ?")); r.Result != "oui" {
		t.Errorf("confirm oui : %+v", r)
	}
	// Répéter tant que : compte jusqu'à 4.
	r := runSteps(t, app, act("set_var", "name", "n", "value", "0"),
		act("repeat_while", "value", "{{n}}", "op", "lt", "compare", "4"),
		act("calc", "expr", "{{n}} + 1"), act("set_var", "name", "n", "value", "{{résultat}}"),
		act("endrepeat"), act("text", "text", "n={{n}}"))
	if !r.OK || r.Result != "n=4" {
		t.Errorf("répéter tant que : %q %s %v", r.Result, r.Error, r.Log)
	}
	// Continuer malgré une erreur : le message est dans {{erreur}}.
	bad := act("file_read", "path", filepath.Join(t.TempDir(), "absent.txt"))
	if r := runSteps(t, app, bad, act("text", "text", "jamais")); r.OK {
		t.Error("étape en échec ignorée sans l'option")
	}
	bad.OnError = "continue"
	r = runSteps(t, app, bad, act("text", "text", "suite ({{erreur}})"))
	if !r.OK || !strings.HasPrefix(r.Result, "suite (") || r.Result == "suite ()" {
		t.Errorf("continuer malgré l'erreur : %q %s", r.Result, r.Error)
	}
	// Variables de contexte.
	p.mu.Lock()
	p.SSID, p.State.Battery = "Maison", 77
	p.mu.Unlock()
	r = runSteps(t, app, act("text", "text", "{{appli-active}}|{{wifi}}|{{batterie}}|{{musique}}|{{jour}}"))
	if !strings.HasPrefix(r.Result, "notepad.exe|Maison|77|Artiste – Titre simulé|") || strings.HasSuffix(r.Result, "{{jour}}") {
		t.Errorf("variables : %q", r.Result)
	}
}

func TestSystemSystem(t *testing.T) {
	app, p := setup(t)
	has := func(s string) bool {
		for _, e := range p.EventsCopy() {
			if strings.Contains(e, s) {
				return true
			}
		}
		return false
	}
	// Sortie audio : par nom partiel, suivante, limitée à une liste, en cours.
	if r := runSteps(t, app, act("audio_device", "op", "set_out", "device", "casque")); r.Result != "Casque (WH-1000XM4 Stereo)" {
		t.Fatalf("sortie par nom : %+v", r)
	}
	if r := runSteps(t, app, act("audio_device", "op", "next_out")); r.Result != "Écran (HDMI)" && r.Result != "Haut-parleurs (Realtek)" {
		t.Fatalf("sortie suivante : %+v", r)
	}
	_ = runSteps(t, app, act("audio_device", "op", "set_out", "device", "casque"))
	if r := runSteps(t, app, act("audio_device", "op", "next_out", "device", "Casque, Haut-parleurs")); r.Result != "Haut-parleurs (Realtek)" {
		t.Fatalf("bascule casque / enceintes : %+v", r)
	}
	if r := runSteps(t, app, act("audio_device", "op", "next_out", "device", "Casque, Haut-parleurs")); r.Result != "Casque (WH-1000XM4 Stereo)" {
		t.Fatalf("bascule retour : %+v", r)
	}
	if r := runSteps(t, app, act("audio_device", "op", "get_out")); r.Result != "Casque (WH-1000XM4 Stereo)" {
		t.Fatalf("sortie en cours : %+v", r)
	}
	if r := runSteps(t, app, act("audio_device", "op", "set_out", "device", "inexistant")); r.OK {
		t.Fatal("sortie inconnue acceptée")
	}
	// Luminosité.
	if r := runSteps(t, app, act("brightness", "op", "set", "level", "40")); r.Result != "40" {
		t.Fatalf("luminosité : %+v", r)
	}
	if r := runSteps(t, app, act("brightness", "op", "up", "level", "80")); r.Result != "100" {
		t.Fatalf("luminosité bornée : %+v", r)
	}
	if r := runSteps(t, app, act("brightness", "op", "down", "level", "25")); r.Result != "75" {
		t.Fatalf("luminosité baissée : %+v", r)
	}
	// Affichage : fréquence, la plus basse, la plus haute, définition.
	if r := runSteps(t, app, act("display_mode", "op", "hz", "hz", "60")); r.Result != "2560 x 1440, 60 Hz" {
		t.Fatalf("60 Hz : %+v", r)
	}
	if r := runSteps(t, app, act("display_mode", "op", "hz_max")); r.Result != "2560 x 1440, 165 Hz" {
		t.Fatalf("fréquence max : %+v", r)
	}
	if r := runSteps(t, app, act("display_mode", "op", "hz", "hz", "75")); r.OK {
		t.Fatal("fréquence absente acceptée")
	}
	if r := runSteps(t, app, act("display_mode", "op", "size", "size", "1920x1080")); r.Result != "1920 x 1080, 144 Hz" {
		t.Fatalf("définition : %+v", r)
	}
	if r := runSteps(t, app, act("display_mode", "op", "get")); r.Result != "1920 x 1080, 144 Hz" {
		t.Fatalf("mode en cours : %+v", r)
	}
	// Fenêtres, souris, frappe, bureaux.
	_ = runSteps(t, app, act("window_place", "op", "resize", "process", "chrome", "size", "1280x720"),
		act("mouse", "op", "click", "pos", "100, 200", "count", "2"), act("mouse", "op", "right"),
		act("type_text", "text", "Bonjour"), act("virtual_desktop", "op", "next"), act("app_volume", "app", "Spotify", "op", "mute"))
	for _, want := range []string{"placer chrome resize 0,0 1280x720", "souris click 100,200 ×2", "souris right ×1", `frappe "Bonjour"`} {
		if !has(want) {
			t.Errorf("événement manquant : %s dans %q", want, p.EventsCopy())
		}
	}
	if r := runSteps(t, app, act("mouse", "op", "move")); r.OK {
		t.Error("déplacement sans position accepté")
	}
	// Capture de la fenêtre active : recadrée.
	p.mu.Lock()
	p.Folders = map[string]string{"pictures": t.TempDir()}
	p.mu.Unlock()
	if r := runSteps(t, app, act("screenshot", "mode", "window", "folder", t.TempDir())); !r.OK || !strings.HasSuffix(r.Result, ".png") {
		t.Errorf("capture de fenêtre : %+v", r)
	}
}

func TestSystemWaitForAndNet(t *testing.T) {
	app, p := setup(t)
	old := dialCheck
	up := true
	var mu sync.Mutex
	dialCheck = func(context.Context, string) bool { mu.Lock(); defer mu.Unlock(); return up }
	defer func() { dialCheck = old }()
	if r := runSteps(t, app, act("net_check")); r.Result != "oui" {
		t.Fatalf("en ligne : %+v", r)
	}
	mu.Lock()
	up = false
	mu.Unlock()
	if r := runSteps(t, app, act("net_check", "host", "nas.local:445")); r.Result != "non" {
		t.Fatalf("hors ligne : %+v", r)
	}
	// Appli ouverte pendant l'attente.
	go func() {
		time.Sleep(300 * time.Millisecond)
		p.mu.Lock()
		p.Procs = map[string]bool{"obs64.exe": true}
		p.mu.Unlock()
	}()
	start := time.Now()
	if r := runSteps(t, app, act("wait_for", "what", "app_open", "target", "obs64", "timeout", "10")); r.Result != "oui" || time.Since(start) > 5*time.Second {
		t.Fatalf("attente d'appli : %+v", r)
	}
	// Délai dépassé : « non », arrêt, ou échec.
	f := filepath.Join(t.TempDir(), "jamais.txt")
	if r := runSteps(t, app, act("wait_for", "what", "file", "target", f, "timeout", "0.3")); r.Result != "non" || !r.OK {
		t.Fatalf("délai (continuer) : %+v", r)
	}
	if r := runSteps(t, app, act("wait_for", "what", "file", "target", f, "timeout", "0.3", "onTimeout", "error")); r.OK {
		t.Fatalf("délai (échec) : %+v", r)
	}
	if r := runSteps(t, app, act("wait_for", "what", "file", "target", f, "timeout", "0.3", "onTimeout", "stop"), act("text", "text", "x")); !r.Stopped {
		t.Fatalf("délai (arrêt) : %+v", r)
	}
	_ = os.WriteFile(f, []byte("x"), 0o644)
	if r := runSteps(t, app, act("wait_for", "what", "file", "target", f, "timeout", "2")); r.Result != "oui" {
		t.Fatalf("fichier présent : %+v", r)
	}
	if r := runSteps(t, app, act("wait_for", "what", "window", "target", "bloc-notes", "timeout", "1")); r.Result != "oui" {
		t.Fatalf("fenêtre : %+v", r)
	}
}

func TestSystemReminders(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	var mu sync.Mutex
	var fired []Reminder
	old := reminders
	reminders = NewReminders(dir, func(r Reminder) { mu.Lock(); fired = append(fired, r); mu.Unlock() })
	defer func() { reminders = old }()
	reminders.Start()
	if r := runSteps(t, app, act("timer", "when", "in", "amount", "1", "unit", "s", "title", "Pâtes", "message", "C'est cuit")); !r.OK || len(r.Result) != 5 {
		t.Fatalf("minuteur : %+v", r)
	}
	if r := runSteps(t, app, act("timer", "when", "at", "time", "25:99")); r.OK {
		t.Fatal("heure invalide acceptée")
	}
	if r := runSteps(t, app, act("timer", "when", "in", "amount", "2", "unit", "h", "title", "Plus tard")); !r.OK {
		t.Fatalf("rappel : %+v", r)
	}
	if l := reminders.List(); len(l) != 2 || l[0].Title != "Pâtes" {
		t.Fatalf("liste : %+v", l)
	}
	// Gardés sur disque : relus par un autre gestionnaire (redémarrage).
	if l := NewReminders(dir, nil).List(); len(l) != 2 {
		t.Fatalf("relecture : %+v", l)
	}
	for i := 0; i < 150; i++ {
		mu.Lock()
		n := len(fired)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(fired) != 1 || fired[0].Title != "Pâtes" || fired[0].Message != "C'est cuit" {
		t.Fatalf("échéance : %+v", fired)
	}
	l := reminders.List()
	if len(l) != 1 || !reminders.Cancel(l[0].ID) || len(reminders.List()) != 0 {
		t.Fatalf("annulation : %+v", l)
	}
}

func TestSystemTriggers(t *testing.T) {
	app, p := setup(t)
	app.auto = NewAutomations(app)
	a := app.auto
	mk := func(id string, tr Trigger) {
		_ = app.store.Put(&Shortcut{ID: id, Name: id, Triggers: []Trigger{tr}, Actions: []Action{act("text", "text", id+":{{entrée}}")}})
	}
	mk("reveil", Trigger{Type: "wake"})
	mk("jeu", Trigger{Type: "app_focus", Process: "valorant.exe, cs2"})
	mk("tic", Trigger{Type: "interval", Level: 5})
	mk("net", Trigger{Type: "online"})
	mk("coupure", Trigger{Type: "offline"})
	mk("titre", Trigger{Type: "media_change", Match: "daft"})
	mk("plein", Trigger{Type: "battery_full", Level: 80})
	count := func(prefix string) int {
		waitIdle(a)
		n := 0
		for _, r := range app.engine.History() {
			if strings.HasPrefix(r.Result, prefix) {
				n++
			}
		}
		return n
	}
	// Réveil : un trou entre deux relevés.
	t0 := time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC)
	a.checkWake(t0)
	a.checkWake(t0.Add(3 * time.Second))
	if count("reveil:") != 0 {
		t.Fatal("réveil sans veille")
	}
	a.checkWake(t0.Add(2 * time.Hour))
	if count("reveil:119") != 1 {
		t.Fatalf("réveil : %+v", app.engine.History())
	}
	// Intervalle.
	a.checkInterval(t0)
	a.checkInterval(t0.Add(4 * time.Minute))
	if count("tic:") != 0 {
		t.Fatal("intervalle trop tôt")
	}
	a.checkInterval(t0.Add(5 * time.Minute))
	a.checkInterval(t0.Add(6 * time.Minute))
	if count("tic:5") != 1 {
		t.Fatalf("intervalle : %+v", app.engine.History())
	}
	// Internet : confirmé sur deux relevés.
	old := dialCheck
	up := true
	var mu sync.Mutex
	dialCheck = func(context.Context, string) bool { mu.Lock(); defer mu.Unlock(); return up }
	defer func() { dialCheck = old }()
	set := func(v bool) { mu.Lock(); up = v; mu.Unlock() }
	a.checkOnline()
	a.checkOnline() // état de départ : en ligne
	set(false)
	a.checkOnline()
	if count("coupure:") != 0 {
		t.Fatal("coupure sur un seul relevé")
	}
	a.checkOnline()
	if count("coupure:") != 1 {
		t.Fatal("coupure non vue")
	}
	set(true)
	a.checkOnline()
	a.checkOnline()
	if count("net:") != 1 {
		t.Fatal("retour d'Internet non vu")
	}
	// Batterie chargée : une fois par charge.
	p.mu.Lock()
	p.State = SenseState{AC: 1, Battery: 70}
	p.mu.Unlock()
	a.checkBatteryFull()
	p.mu.Lock()
	p.State.Battery = 81
	p.mu.Unlock()
	a.checkBatteryFull()
	a.checkBatteryFull()
	if count("plein:81") != 1 {
		t.Fatalf("batterie chargée : %+v", app.engine.History())
	}
}

func TestPickHelpers(t *testing.T) {
	modes := []DisplayMode{{2560, 1440, 165}, {2560, 1440, 144}, {2560, 1440, 59}, {1920, 1080, 60}}
	cur := DisplayMode{2560, 1440, 144}
	if m, err := pickDisplayMode(modes, cur, 0, 0, 60); err != nil || m.Hz != 59 {
		t.Errorf("60 Hz demandé, 59 proposé : %+v %v", m, err)
	}
	if m, _ := pickDisplayMode(modes, cur, 0, 0, -2); m.Hz != 59 {
		t.Errorf("la plus basse : %+v", m)
	}
	if m, err := pickDisplayMode(modes, cur, 1920, 1080, 0); err != nil || m != (DisplayMode{1920, 1080, 60}) {
		t.Errorf("définition sans fréquence : %+v %v", m, err)
	}
	if _, err := pickDisplayMode(modes, cur, 1280, 720, 0); err == nil {
		t.Error("définition absente acceptée")
	}
	if a, b, ok := twoInts("1280 x 720"); !ok || a != 1280 || b != 720 {
		t.Errorf("twoInts : %d %d", a, b)
	}
	if _, _, ok := twoInts("grand"); ok {
		t.Error("twoInts sans nombres")
	}
	if _, err := pickAudioDevice(nil, "x"); err == nil {
		t.Error("aucun périphérique")
	}
}
