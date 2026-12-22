package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// ---------------------------------------------------------------------------
// Copies de sécurité : avant la première modification de chaque jour, les
// raccourcis et réglages tels qu'ils étaient sont gardés dans le dossier
// « copies ». Un fichier abîmé (coupure de courant, disque) est repris tout
// seul depuis la plus récente, et on peut revenir à l'une d'elles.

const copiesKept = 14

// backupCopy : une copie, dans un seul fichier.
type backupCopy struct {
	At        int64           `json:"at"` // millisecondes Unix
	Version   string          `json:"version"`
	Shortcuts json.RawMessage `json:"shortcuts"`
	Config    json.RawMessage `json:"config"`
}

// CopyInfo : une copie, telle que la page Réglages la montre.
type CopyInfo struct {
	ID        string `json:"id"`
	At        int64  `json:"at"`
	Shortcuts int    `json:"shortcuts"`
	Pages     int    `json:"pages"`
}

var copyName = regexp.MustCompile(`^copie-\d{4}-\d{2}-\d{2}(-\d{6})?$`)

func (s *Store) copiesDir() string { return filepath.Join(s.dir, "copies") }

// dailyCopyLocked garde l'état du disque avant la première écriture du jour.
func (s *Store) dailyCopyLocked() {
	today := time.Now().Format("2006-01-02")
	if s.copyDay == today {
		return
	}
	s.copyDay = today
	name := "copie-" + today
	if _, err := os.Stat(filepath.Join(s.copiesDir(), name+".json")); err == nil {
		return // Declic relancé dans la journée
	}
	if err := s.copyNowLocked(name); err != nil {
		logf("copie de sécurité : %v", err)
	}
}

// copyNowLocked copie les fichiers du disque, s'ils sont lisibles et différents
// de la dernière copie.
func (s *Store) copyNowLocked(name string) error {
	sc, err := os.ReadFile(filepath.Join(s.dir, "shortcuts.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil // premier lancement : rien à garder
	}
	if err != nil {
		return err
	}
	cfg, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if err != nil {
		return err
	}
	c := backupCopy{At: time.Now().UnixMilli(), Version: version, Shortcuts: compactJSON(sc), Config: compactJSON(cfg)}
	if c.Shortcuts == nil || c.Config == nil {
		return errors.New("fichiers illisibles, copie sautée")
	}
	ids := s.copyIDs()
	if len(ids) > 0 {
		if last, err := s.readCopy(ids[0]); err == nil && bytes.Equal(last.Shortcuts, c.Shortcuts) && bytes.Equal(last.Config, c.Config) {
			return nil
		}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.copiesDir(), 0o700); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(s.copiesDir(), name+".json"), b); err != nil {
		return err
	}
	if ids = s.copyIDs(); len(ids) > copiesKept {
		for _, id := range ids[copiesKept:] {
			_ = os.Remove(filepath.Join(s.copiesDir(), id+".json"))
		}
	}
	return nil
}

// loadJSON lit un fichier de données. Verrouillé un instant (antivirus,
// sauvegarde en ligne), il est relu ; abîmé, il est mis de côté : dans les deux
// cas, le prochain enregistrement n'efface pas ce qu'il contenait.
func loadJSON(path string, v any) error {
	b, err := readRetry(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		if err = json.Unmarshal(b, v); err == nil {
			return nil
		}
	}
	aside := path + ".abime-" + time.Now().Format("20060102-150405")
	if cerr := copyFile(path, aside); cerr != nil {
		aside = "copie impossible : " + cerr.Error()
	}
	logf("%s illisible (%v), mis de côté : %s", filepath.Base(path), err, filepath.Base(aside))
	return err
}

// compactJSON : le même JSON sans mise en forme, nil s'il est abîmé.
func compactJSON(b []byte) json.RawMessage {
	var out bytes.Buffer
	if json.Compact(&out, b) != nil {
		return nil
	}
	return out.Bytes()
}

// copyIDs : les copies présentes, la plus récente d'abord.
func (s *Store) copyIDs() []string {
	entries, _ := os.ReadDir(s.copiesDir())
	var out []string
	for _, e := range entries {
		if id := e.Name(); !e.IsDir() && filepath.Ext(id) == ".json" && copyName.MatchString(id[:len(id)-5]) {
			out = append(out, id[:len(id)-5])
		}
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

func (s *Store) readCopy(id string) (*backupCopy, error) {
	if !copyName.MatchString(id) {
		return nil, errors.New(T("copie introuvable"))
	}
	b, err := os.ReadFile(filepath.Join(s.copiesDir(), id+".json"))
	if err != nil {
		return nil, errors.New(T("copie introuvable"))
	}
	var c backupCopy
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, errors.New(T("copie illisible"))
	}
	return &c, nil
}

// decode : le contenu d'une copie.
func (c *backupCopy) decode() ([]*Shortcut, Config, error) {
	var list []*Shortcut
	var cfg Config
	if json.Unmarshal(c.Shortcuts, &list) != nil || json.Unmarshal(c.Config, &cfg) != nil {
		return nil, cfg, errors.New(T("copie illisible"))
	}
	list = slices.DeleteFunc(list, func(sc *Shortcut) bool { return sc == nil })
	for _, sc := range list {
		normalize(sc)
	}
	return list, cfg, nil
}

// lastGoodCopy : la copie lisible la plus récente (fichiers abîmés au démarrage).
func (s *Store) lastGoodCopy() (*backupCopy, bool) {
	for _, id := range s.copyIDs() {
		if c, err := s.readCopy(id); err == nil {
			if _, _, err := c.decode(); err == nil {
				return c, true
			}
		}
	}
	return nil, false
}

func (c *backupCopy) day() string { return time.UnixMilli(c.At).Format("02/01/2006") }

func (s *Store) Copies() []CopyInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []CopyInfo{}
	for _, id := range s.copyIDs() {
		c, err := s.readCopy(id)
		if err != nil {
			continue
		}
		list, cfg, err := c.decode()
		if err != nil {
			continue
		}
		out = append(out, CopyInfo{ID: id, At: c.At, Shortcuts: len(list), Pages: len(cfg.LauncherPages)})
	}
	return out
}

// RestoreCopy reprend raccourcis, pages et abréviations d'une copie. L'état
// actuel est copié juste avant, et les raccourcis absents de la copie vont à la
// corbeille (ils sont renvoyés, pour retirer leurs icônes). Les autres réglages
// (jeton du téléphone, ports, connexions) ne bougent pas.
func (s *Store) RestoreCopy(id string) ([]*Shortcut, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.readCopy(id)
	if err != nil {
		return nil, err
	}
	list, cfg, err := c.decode()
	if err != nil {
		return nil, err
	}
	if err := s.copyNowLocked("copie-" + time.Now().Format("2006-01-02-150405")); err != nil {
		return nil, err
	}
	next := map[string]*Shortcut{}
	for _, sc := range list {
		sc.Installed = nil
		if cur := s.shortcuts[sc.ID]; cur != nil {
			sc.Installed = cur.Installed // ses icônes Windows sont toujours là
		}
		next[sc.ID] = sc
	}
	var removed []*Shortcut
	for _, sc := range s.listLocked() {
		if next[sc.ID] == nil {
			removed = append(removed, sc)
			s.trashAddLocked(sc, nil)
		}
	}
	s.shortcuts = next
	s.ownConfigLocked()
	if len(cfg.LauncherPages) > 0 {
		s.config.LauncherPages = cfg.LauncherPages
	}
	s.config.Abbrevs = cfg.Abbrevs
	if err := s.saveConfigLocked(); err != nil {
		return nil, err
	}
	return removed, s.saveShortcutsLocked()
}

func (a *App) copyRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/copies", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.store.Copies())
	})
	api.HandleFunc("POST /api/copies/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
		removed, err := a.store.RestoreCopy(r.PathValue("id"))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		for _, sc := range removed {
			plat.RemoveIcon(sc)
		}
		plat.HotkeysChanged()
		a.applyAbbrevs()
		a.applyBasket()
		a.applyWebExt()
		logf("retour à la copie %s (%d raccourci(s) mis à la corbeille)", r.PathValue("id"), len(removed))
		writeJSON(w, 200, map[string]int{"trashed": len(removed)})
	})
}
