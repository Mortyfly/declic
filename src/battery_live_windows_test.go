//go:build windows

package main

import (
	"os"
	"testing"
)

// Lecture réelle des appareils du PC : DECLIC_LIVE=1 go test -run TestLiveBatteries -v -count=1
// (une souris Lightspeed en veille ne répond pas : la bouger avant)
func TestLiveBatteries(t *testing.T) {
	if os.Getenv("DECLIC_LIVE") == "" {
		t.Skip("lecture du matériel réel : DECLIC_LIVE=1")
	}
	for _, d := range readBatteries() {
		t.Logf("%-10s %-9s %-32s %4d%% charge=%v plein=%v approx=%v connecté=%v", d.Source, d.Kind, d.Name, d.Level, d.Charging, d.Full, d.Approx, d.Connected)
	}
}
