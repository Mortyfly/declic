package main

import (
	"os"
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
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
