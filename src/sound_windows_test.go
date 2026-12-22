package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Décodage par Media Foundation d'un WAV 16 bits stéréo, puis lecture.
func TestDecodeSoundWindows(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bip.wav")
	n := 4410
	data := make([]byte, n*4)
	for i := 0; i < n; i++ {
		v := int16((i % 100) * 300)
		binary.LittleEndian.PutUint16(data[i*4:], uint16(v))
		binary.LittleEndian.PutUint16(data[i*4+2:], uint16(-v))
	}
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(data)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 2)
	binary.LittleEndian.PutUint32(h[24:], 44100)
	binary.LittleEndian.PutUint32(h[28:], 44100*4)
	binary.LittleEndian.PutUint16(h[32:], 4)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(data)))
	_ = os.WriteFile(p, append(h, data...), 0o644)
	s, err := decodeSound(p)
	if err != nil {
		t.Skip("Media Foundation indisponible ici :", err)
	}
	t.Logf("décodé : %d canaux, %d Hz, %d octets, %v ; sorties : %q", s.Channels, s.Rate, len(s.Data), s.Duration(), soundOutputs())
	if s.Channels != 2 || s.Rate != soundRate || len(s.Data) < len(data)*9/10 {
		t.Fatalf("décodage : %d canaux, %d Hz, %d octets", s.Channels, s.Rate, len(s.Data))
	}
	stop := make(chan struct{})
	if err := playPCM(s, "", 0.3, stop); err != nil {
		t.Logf("lecture (sans carte son ici) : %v", err)
	}
	if _, err := soundOutputID("sortie qui n'existe pas"); err == nil {
		t.Fatal("sortie inconnue acceptée")
	}
}
