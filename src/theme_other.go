//go:build !windows

package main

import "os"

func systemAccent() (light, dark string) { return "", "" }
func systemDark() bool                   { return false }

// Pas de fenêtre transparente hors de Windows 11 (DECLIC_FAKE_EFFECT=1 pour
// tester l'affichage).
func effectSupported() bool { return os.Getenv("DECLIC_FAKE_EFFECT") == "1" }
