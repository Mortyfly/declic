package main

import (
	"testing"
	"unsafe"
)

// Sous Wine : les nouvelles fonctions Windows ne plantent pas et les
// structures ont la taille attendue par Windows.
func TestSystemWindowsNoCrash(t *testing.T) {
	if n := unsafe.Sizeof(devMode{}); n != 220 {
		t.Fatalf("DEVMODEW : %d octets, 220 attendus", n)
	}
	if n := unsafe.Sizeof(kbInput{}); n != 40 {
		t.Fatalf("INPUT : %d octets, 40 attendus", n)
	}
	if n := unsafe.Sizeof(physicalMonitor{}); n != 264 {
		t.Fatalf("PHYSICAL_MONITOR : %d octets, 264 attendus", n)
	}
	p := &winPlatform{}
	modes, cur, err := p.DisplayModes()
	t.Logf("affichage : %d modes, actuel %+v, %v", len(modes), cur, err)
	if err == nil && (cur.W <= 0 || cur.H <= 0) {
		t.Fatalf("mode actuel invalide : %+v", cur)
	}
	if err == nil {
		if err := p.SetDisplayMode(cur.W, cur.H, cur.Hz); err != nil {
			t.Fatalf("remettre le mode actuel : %v", err)
		}
	}
	out, err := p.AudioDevices(false)
	t.Logf("sorties audio : %+v %v", out, err)
	in, err := p.AudioDevices(true)
	t.Logf("micros : %+v %v", in, err)
	_, err = p.SetAudioDevice(false, "périphérique inexistant")
	t.Logf("sortie inconnue : %v", err)
	if err == nil {
		t.Fatal("sortie inconnue acceptée")
	}
	b, err := p.Brightness()
	t.Logf("luminosité : %d %v", b, err)
	t.Logf("fenêtres : %+v", p.Windows())
	t.Logf("écrans : %d", len(displayMonitors()))
	if err := p.WindowPlace("appli-inexistante", "left", 0, 0, 0, 0); err == nil {
		t.Fatal("fenêtre d'une appli absente placée")
	}
	pos, err := p.Mouse("pos", mouseHere, mouseHere, 1)
	t.Logf("souris : %s %v", pos, err)
	if _, err := p.Mouse("move", 40, 30, 1); err != nil {
		t.Fatal(err)
	}
	if pos, _ := p.Mouse("pos", mouseHere, mouseHere, 1); pos != "40,30" {
		t.Logf("position après déplacement : %s (Wine sans écran ?)", pos)
	}
	c, err := p.PixelColor(5, 5, false)
	t.Logf("couleur : %s %v", c, err)
	x, y, w, h, ok := p.ActiveWindowRect()
	t.Logf("fenêtre active : %d,%d %dx%d %v", x, y, w, h, ok)
	if got := utf16Encode('😀'); len(got) != 2 || got[0] != 0xD83D || got[1] != 0xDE00 {
		t.Fatalf("UTF-16 : %x", got)
	}
}
