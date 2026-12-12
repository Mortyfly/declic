//go:build windows

package main

import "testing"

func TestDPAPIRoundTrip(t *testing.T) {
	p := &winPlatform{}
	enc, err := p.Protect([]byte("mot de passe é"))
	if err != nil {
		t.Fatal(err)
	}
	if string(enc) == "mot de passe é" {
		t.Fatal("non chiffré")
	}
	dec, err := p.Unprotect(enc)
	if err != nil || string(dec) != "mot de passe é" {
		t.Fatalf("%q %v", dec, err)
	}
}
