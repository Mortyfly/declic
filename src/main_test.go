package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Les tests ne touchent jamais aux données de la personne qui les lance : sans
// ce dossier à part, certains écriraient dans son %APPDATA%\Declic.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "declic-tests-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("DECLIC_DATA", dir)
	// Les dossiers simulés (Images, Vidéos…) partent de celui de la personne :
	// une capture d'essai n'a rien à y faire.
	home := filepath.Join(dir, "maison")
	_ = os.MkdirAll(home, 0o755)
	_ = os.Setenv("USERPROFILE", home)
	_ = os.Setenv("HOME", home)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
