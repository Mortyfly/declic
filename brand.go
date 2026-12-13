package main

import (
	"os"
	"path/filepath"
	"strings"
)

// Le nom s'écrivait « Déclic » jusqu'à la version 0.32. Les dossiers et
// entrées déjà créés sous l'ancien nom restent valables : rien n'est
// déplacé ni perdu chez l'utilisateur.
const oldBrand = "Déclic"

// brandDir : dossier « … Declic » de parent, ou l'ancien « … Déclic » s'il
// existe déjà et pas le nouveau (les fichiers restent au même endroit).
func brandDir(parent, name string) string {
	p := filepath.Join(parent, name)
	old := filepath.Join(parent, strings.ReplaceAll(name, appName, oldBrand))
	if old == p {
		return p
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if _, err := os.Stat(old); err == nil {
		return old
	}
	return p
}

// newBrandPath : chemin enregistré avant 0.33 (dossier « Déclic »), tel qu'il
// est devenu une fois le dossier renommé.
func newBrandPath(p string) string {
	sep := string(filepath.Separator)
	return strings.ReplaceAll(p, sep+oldBrand+sep, sep+appName+sep)
}
