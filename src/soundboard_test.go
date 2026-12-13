//go:build !windows

package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeWav(t *testing.T, path string, samples []int16, rate int) {
	t.Helper()
	data := make([]byte, len(samples)*2)
	for i, v := range samples {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(data)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 1)
	binary.LittleEndian.PutUint32(h[24:], uint32(rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(data)))
	if err := os.WriteFile(path, append(h, data...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSoundboard(t *testing.T) {
	old, oldPlay := plugins, soundPlay
	t.Cleanup(func() {
		if plugins != nil {
			plugins.StopAll()
		}
		plugins, soundPlay = old, oldPlay
	})
	plat = &otherPlatform{}
	dir := t.TempDir()
	writeWav(t, filepath.Join(dir, "Applaudissements.wav"), []int16{1000, -1000, 20000, -20000}, 8000)
	writeWav(t, filepath.Join(dir, "Bruh.wav"), make([]int16, 8000), 8000) // 1 s
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)

	var mu sync.Mutex
	var played []string
	soundPlay = func(s *pcmSound, output string, volume float64, stop <-chan struct{}) error {
		if _, err := soundOutputID(output); err != nil {
			return err
		}
		mu.Lock()
		played = append(played, fmt.Sprintf("%s|%.2f", output, volume))
		mu.Unlock()
		select {
		case <-stop:
		case <-time.After(s.Duration()):
		}
		return nil
	}
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	plugins.fire = func(string, string, string) {}
	on := true
	if err := plugins.Configure("soundboard", &on, map[string]string{"folder": dir, "output": "CABLE Input", "monitor": "true", "volume": "50", "monitorVolume": "20 %"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "sons prêts", func() bool { s, m := pluginStatus("soundboard"); return s == "ok" && strings.Contains(m, "2") })
	wd, _, ok := plugins.Widget("soundboard.sons")
	if !ok {
		t.Fatal("widget absent")
	}
	var labels []string
	for _, b := range wd.Buttons {
		labels = append(labels, b.Label)
	}
	if strings.Join(labels, ",") != "Applaudissements,Bruh,Stop" {
		t.Fatalf("touches : %v", labels)
	}
	ctx := context.Background()
	// Par son nom sans extension, sur le câble virtuel et la sortie habituelle.
	if r, err := plugins.Do(ctx, "soundboard", "play", map[string]string{"sound": "bruh"}); err != nil || r != "Bruh.wav" {
		t.Fatalf("lecture : %q %v", r, err)
	}
	waitForMsg(t, "deux sorties", func() bool { mu.Lock(); defer mu.Unlock(); return len(played) == 2 })
	mu.Lock()
	got := strings.Join(played, " ")
	mu.Unlock()
	// Le câble (les autres) à 50 %, le casque (sortie habituelle) réglé à part, à 20 %.
	if !strings.Contains(" "+got+" ", " CABLE Input|0.50 ") || !strings.Contains(" "+got+" ", " |0.20 ") {
		t.Fatalf("sorties : %s", got)
	}
	waitForMsg(t, "état « un son joue »", func() bool { return pluginStateVal("soundboard", "playing") == T("oui") })
	// Stop : tout s'arrête.
	if _, err := plugins.Do(ctx, "soundboard", "stop", nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "arrêt", func() bool { return pluginStateVal("soundboard", "playing") == T("non") })
	// Sortie inconnue : erreur claire, tout de suite.
	if _, err := plugins.Do(ctx, "soundboard", "play", map[string]string{"sound": "Bruh", "output": "Casque inexistant"}); err == nil {
		t.Fatal("sortie inconnue acceptée")
	}
	if _, err := plugins.Do(ctx, "soundboard", "play", map[string]string{"sound": "inconnu"}); err == nil {
		t.Fatal("son inconnu accepté")
	}
}

func TestSoundLabel(t *testing.T) {
	for in, want := range map[string]string{
		"/Sons/filthy_frank_oh_my_god.mp3": "Filthy frank oh my god",
		"/s/mario-falling.wav":             "Mario falling",
		"/s/__.mp3":                        "__.mp3",
		"/s/éclat.mp3":                     "Éclat",
	} {
		if got := soundLabel(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}

func TestPCMConversions(t *testing.T) {
	s, _ := toPCM16([]byte{0, 255, 128}, 1, 8000, 8) // 8 bits non signés
	if v := int16(binary.LittleEndian.Uint16(s.Data[0:])); v != -32768 {
		t.Fatalf("8 bits : %d", v)
	}
	if v := int16(binary.LittleEndian.Uint16(s.Data[4:])); v != 0 {
		t.Fatalf("8 bits milieu : %d", v)
	}
	s, _ = toPCM16([]byte{0x00, 0x34, 0x12}, 1, 8000, 24)
	if v := int16(binary.LittleEndian.Uint16(s.Data)); v != 0x1234 {
		t.Fatalf("24 bits : %x", v)
	}
	p := &pcmSound{Data: []byte{0x00, 0x40, 0x00, 0xC0}, Channels: 1, Rate: 2}
	h := p.scaled(0.5)
	if int16(binary.LittleEndian.Uint16(h[0:])) != 0x2000 || int16(binary.LittleEndian.Uint16(h[2:])) != -0x2000 {
		t.Fatalf("volume : %v", h)
	}
	if p.Duration() != time.Second {
		t.Fatalf("durée : %v", p.Duration())
	}
}
