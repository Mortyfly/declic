package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ---------------------------------------------------------------------------
// Corbeille : un raccourci supprimé reste récupérable 30 jours.

const trashKeep = 30 * 24 * time.Hour

type TrashItem struct {
	Shortcut  *Shortcut `json:"shortcut"`
	DeletedAt int64     `json:"deletedAt"`
	Pages     []string  `json:"pages,omitempty"` // pages du lanceur où il figurait
}

func (s *Store) trashPath() string { return filepath.Join(s.dir, "corbeille.json") }

func (s *Store) loadTrashLocked() []TrashItem {
	list := []TrashItem{}
	if b, err := os.ReadFile(s.trashPath()); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	cut := time.Now().Add(-trashKeep).UnixMilli()
	return slices.DeleteFunc(list, func(t TrashItem) bool { return t.Shortcut == nil || t.DeletedAt < cut })
}

func (s *Store) saveTrashLocked(list []TrashItem) error {
	if len(list) == 0 {
		err := os.Remove(s.trashPath())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	b, _ := json.MarshalIndent(list, "", " ")
	return writeFileAtomic(s.trashPath(), b)
}

func (s *Store) trashAddLocked(sc *Shortcut, pages []string) {
	list := append([]TrashItem{{Shortcut: sc, DeletedAt: time.Now().UnixMilli(), Pages: pages}}, s.loadTrashLocked()...)
	if len(list) > 200 {
		list = list[:200]
	}
	if err := s.saveTrashLocked(list); err != nil {
		logf("corbeille : %v", err)
	}
}

func (s *Store) Trash() []TrashItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadTrashLocked()
}

// Restore remet un raccourci de la corbeille (sans ses icônes Windows,
// retirées à la suppression).
func (s *Store) Restore(id string) (*Shortcut, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.loadTrashLocked()
	i := slices.IndexFunc(list, func(t TrashItem) bool { return t.Shortcut.ID == id })
	if i < 0 {
		return nil, errors.New("introuvable dans la corbeille")
	}
	it := list[i]
	sc := it.Shortcut
	if _, taken := s.shortcuts[sc.ID]; taken {
		sc.ID = newID()
	}
	sc.Installed = nil
	sc.Order = len(s.shortcuts)
	for _, other := range s.shortcuts {
		if sc.Hotkey != "" && other.Hotkey == sc.Hotkey {
			sc.Hotkey = "" // la touche a été reprise entre-temps
		}
	}
	s.shortcuts[sc.ID] = sc
	for p := range s.config.LauncherPages {
		if slices.Contains(it.Pages, s.config.LauncherPages[p].ID) {
			s.config.LauncherPages[p].Items = append(slices.Clone(s.config.LauncherPages[p].Items), sc.ID)
		}
	}
	_ = s.saveConfigLocked()
	if err := s.saveShortcutsLocked(); err != nil {
		return nil, err
	}
	return sc, s.saveTrashLocked(slices.Delete(list, i, i+1))
}

// Purge efface définitivement un élément (id) ou toute la corbeille (id vide).
func (s *Store) Purge(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return s.saveTrashLocked(nil)
	}
	list := s.loadTrashLocked()
	return s.saveTrashLocked(slices.DeleteFunc(list, func(t TrashItem) bool { return t.Shortcut.ID == id }))
}

func (a *App) trashRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/trash", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.store.Trash())
	})
	api.HandleFunc("POST /api/trash/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
		sc, err := a.store.Restore(r.PathValue("id"))
		if err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		if sc.Hotkey != "" {
			plat.HotkeysChanged()
		}
		a.refreshFileMenu(false)
		writeJSON(w, 200, sc)
	})
	api.HandleFunc("DELETE /api/trash/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.store.Purge(r.PathValue("id")); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("DELETE /api/trash", func(w http.ResponseWriter, r *http.Request) {
		if err := a.store.Purge(""); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
