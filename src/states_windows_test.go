//go:build windows

package main

import "testing"

// Sous Wine : rien ne doit planter, même sans son, sans Wi-Fi ni WinRT.
func TestWindowsStatesNoCrash(t *testing.T) {
	p := &winPlatform{}
	m, err := p.AudioMuted(false)
	t.Logf("son coupé : %v %v", m, err)
	m, err = p.AudioMuted(true)
	t.Logf("micro coupé : %v %v", m, err)
	w, err := p.WifiRadio()
	t.Logf("wifi : %v %v", w, err)
	l, cur, err := p.KeyboardLayouts()
	t.Logf("claviers : %+v actif %s %v", l, cur, err)
	lt, err := p.ThemeLight()
	t.Logf("thème clair : %v %v", lt, err)
	pl, err := mediaPlayingWinRT()
	t.Logf("lecture : %v %v", pl, err)
}
