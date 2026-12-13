//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Passage version Store ↔ version téléchargée : détection, reprise avec
// sauvegarde, copie vers la version Store.
func TestStoreSwitch(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "Documents")
	plat = &otherPlatform{Folders: map[string]string{"documents": docs}}
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "Local"))
	own := filepath.Join(root, "Roaming", "Declic")
	_ = os.MkdirAll(own, 0o755)
	_ = os.WriteFile(filepath.Join(own, "shortcuts.json"), []byte(`["ancien"]`), 0o600)
	_ = os.WriteFile(filepath.Join(own, "local.secret"), []byte("secret-a-moi"), 0o600)

	if storePackageDir() != "" || storeSwitchWarning(own) != "" {
		t.Fatal("aucune version Store : rien à signaler")
	}
	// Version Store installée, avec des raccourcis plus récents.
	st := filepath.Join(root, "Local", "Packages", "MortyFly.Dclic_abc123", "LocalCache", "Roaming", "Declic")
	_ = os.MkdirAll(filepath.Join(st, "icons"), 0o755)
	_ = os.WriteFile(filepath.Join(st, "shortcuts.json"), []byte(`["store"]`), 0o600)
	_ = os.WriteFile(filepath.Join(st, "config.json"), []byte(`{}`), 0o600)
	_ = os.WriteFile(filepath.Join(st, "icons", "a.ico"), []byte("ico"), 0o600)
	_ = os.WriteFile(filepath.Join(st, "local.secret"), []byte("secret-du-store"), 0o600)
	future := time.Now().Add(time.Hour)
	_ = os.Chtimes(filepath.Join(st, "shortcuts.json"), future, future)
	if storeDataDir() != st {
		t.Fatalf("dossier Store : %q", storeDataDir())
	}
	if w := storeSwitchWarning(own); !strings.Contains(w, "plus récents") {
		t.Fatalf("avertissement attendu : %q", w)
	}

	// Reprise demandée : appliquée au démarrage, avec sauvegarde.
	_ = os.WriteFile(filepath.Join(own, takeBackMarker), []byte("1"), 0o600)
	msg := applyPendingTakeBack(own)
	if !strings.Contains(msg, "repris") {
		t.Fatalf("reprise : %q", msg)
	}
	b, _ := os.ReadFile(filepath.Join(own, "shortcuts.json"))
	if string(b) != `["store"]` {
		t.Fatalf("raccourcis non repris : %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(own, "icons", "a.ico")); string(b) != "ico" {
		t.Fatal("icônes non reprises")
	}
	if b, _ := os.ReadFile(filepath.Join(own, "local.secret")); string(b) != "secret-a-moi" {
		t.Fatal("le secret local ne doit pas être copié")
	}
	if _, err := os.Stat(filepath.Join(own, takeBackMarker)); err == nil {
		t.Fatal("la demande doit être effacée")
	}
	zips, _ := filepath.Glob(filepath.Join(docs, "Declic - sauvegardes", "*.zip"))
	if len(zips) != 1 {
		t.Fatalf("sauvegarde attendue : %v", zips)
	}
	if applyPendingTakeBack(own) != "" {
		t.Fatal("sans demande, rien ne se passe")
	}

	// Copie vers la version Store.
	_ = os.WriteFile(filepath.Join(own, "shortcuts.json"), []byte(`["nouveau"]`), 0o600)
	if err := copyData(own, st); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(st, "shortcuts.json")); string(b) != `["nouveau"]` {
		t.Fatalf("copie vers le Store : %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(st, "local.secret")); string(b) != "secret-du-store" {
		t.Fatal("le secret de la version Store ne doit pas être écrasé")
	}
}
