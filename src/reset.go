package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// ---------------------------------------------------------------------------
// « Repartir de zéro » : sauvegarde d'abord, puis Declic redevient comme au
// premier lancement (raccourcis gardés si demandé). Ce que Declic avait posé
// dans Windows est retiré : démarrage, Envoyer vers, menus clic droit, icônes.

// Reset remplace réglages (et raccourcis si keep=false) par ceux d'origine.
func (s *Store) Reset(keep bool) error {
	s.mu.Lock()
	dir := s.dir
	s.mu.Unlock()
	_ = os.Remove(filepath.Join(dir, "config.json"))
	_ = os.Remove(filepath.Join(dir, "onboarded.ok"))
	if !keep {
		_ = os.Remove(filepath.Join(dir, "shortcuts.json"))
		_ = os.Remove(filepath.Join(dir, "corbeille.json"))
	}
	_ = os.WriteFile(filepath.Join(dir, "onboarding.todo"), []byte("1"), 0o600)
	fresh, err := OpenStore(dir)
	if err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(dir, "onboarded.ok"))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = fresh.config
	s.configRev++
	s.config.Onboarded = false // l'assistant revient, même si des raccourcis sont gardés
	if !keep {
		s.shortcuts = fresh.shortcuts
	}
	if err := s.saveConfigLocked(); err != nil {
		return err
	}
	return s.saveShortcutsLocked()
}

func (a *App) backupData() (string, error) {
	var files []string
	for _, n := range []string{"config.json", "shortcuts.json", "clipboard.json", "rangement.json", "connexions.json"} {
		p := filepath.Join(a.store.dir, n)
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	dir := brandDir(plat.KnownFolder("documents"), "Declic - sauvegardes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return zipPaths(files, filepath.Join(dir, "Sauvegarde "+time.Now().Format("2006-01-02 15-04")+".zip"))
}

func (a *App) hReset(w http.ResponseWriter, r *http.Request) {
	var body struct{ KeepShortcuts bool }
	_ = readJSON(r, &body)
	backup, err := a.backupData()
	if err != nil {
		writeErr(w, 500, "sauvegarde impossible, rien n'a été effacé : "+err.Error())
		return
	}
	old := a.store.Config()
	// Ce que Declic avait installé dans Windows.
	if old.Autostart {
		_ = plat.SetAutostart(false)
	}
	if old.SendTo {
		_ = plat.SetSendTo(false)
	}
	if !body.KeepShortcuts {
		for _, sc := range a.store.List() {
			if len(sc.Installed) > 0 {
				plat.RemoveIcon(sc)
			}
		}
	}
	plugins.Reset()
	if err := a.store.Reset(body.KeepShortcuts); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if a.clips != nil {
		a.clips.Clear()
	}
	if a.outbox != nil {
		for _, it := range a.outbox.List() {
			a.outbox.Delete(it.ID)
		}
	}
	a.refreshFileMenu(true)
	plat.HotkeysChanged()
	if a.bridge != nil {
		a.bridge.Apply()
	}
	logf("réinitialisation (raccourcis gardés : %v), sauvegarde : %s", body.KeepShortcuts, backup)
	writeJSON(w, 200, map[string]string{"backup": backup, "message": fmt.Sprintf("Declic est reparti de zéro. Sauvegarde : %s", backup)})
}
