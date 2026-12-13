//go:build !windows

package main

import (
	"encoding/binary"
	"errors"
	"os"
	"time"
)

const soundMaxPCM = 200 << 20

// Hors Windows (tests) : WAV PCM seulement, et une lecture simulée.
func soundOutputs() []string { return []string{"Haut-parleurs", "CABLE Input (VB-Audio Virtual C"} }

func soundOutputID(name string) (uintptr, error) {
	if name == "" {
		return 0, nil
	}
	for i, n := range soundOutputs() {
		if fold(n) == fold(name) || len(name) > 3 && len(n) >= len(name) && fold(n[:len(name)]) == fold(name) {
			return uintptr(i), nil
		}
	}
	return 0, errors.New(T("sortie audio introuvable : ") + name)
}

func decodeSound(path string) (*pcmSound, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errors.New(T("format audio non lu : ") + path)
	}
	ch := int(binary.LittleEndian.Uint16(b[22:]))
	rate := int(binary.LittleEndian.Uint32(b[24:]))
	bits := int(binary.LittleEndian.Uint16(b[34:]))
	return toPCM16(b[44:], ch, rate, bits)
}

func playPCM(s *pcmSound, output string, volume float64, stop <-chan struct{}) error {
	if _, err := soundOutputID(output); err != nil {
		return err
	}
	select {
	case <-stop:
	case <-time.After(s.Duration()):
	}
	return nil
}
