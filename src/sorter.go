package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Rangement : chaque dossier choisi (Téléchargements, Bureau, Captures…) a
// ses règles et son rythme. Seuls les fichiers posés à la racine du dossier
// sont rangés ; les sous-dossiers ne sont jamais touchés. Rien n'est jamais
// supprimé : un fichier est déplacé (sans écraser), et chaque rangement
// s'annule depuis son journal.

// SortFolder : un dossier à ranger.
type SortFolder struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Dir   string     `json:"dir"`
	When  string     `json:"when"`           // manual (à la demande), arrival (dès qu'un fichier arrive), daily
	Time  string     `json:"time,omitempty"` // daily : « 18:00 »
	Off   bool       `json:"off,omitempty"`  // en pause
	Rules []SortRule `json:"rules"`
}

// SortRule : les fichiers qui remplissent toutes les conditions données
// vont dans Folder (sous-dossier, éventuellement « Captures/{{année}} »,
// ou chemin complet).
type SortRule struct {
	Folder    string   `json:"folder"`
	Exts      []string `json:"exts"`
	Name      string   `json:"name,omitempty"`      // le nom contient (sans tenir compte des majuscules)
	OlderDays int      `json:"olderDays,omitempty"` // modifié il y a plus de N jours
	MinMB     float64  `json:"minMB,omitempty"`     // plus gros que N Mo
}

// conditions : la règle a au moins une condition (sinon elle ne range rien).
func (r SortRule) conditions() bool {
	return len(r.Exts) > 0 || strings.TrimSpace(r.Name) != "" || r.OlderDays > 0 || r.MinMB > 0
}

func (r SortRule) matches(name string, info os.FileInfo, now time.Time) bool {
	if !r.conditions() {
		return false
	}
	if len(r.Exts) > 0 {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		ok := false
		for _, e := range r.Exts {
			if ext != "" && strings.TrimPrefix(strings.ToLower(strings.TrimSpace(e)), ".") == ext {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if n := strings.TrimSpace(r.Name); n != "" && !strings.Contains(strings.ToLower(name), strings.ToLower(n)) {
		return false
	}
	if r.OlderDays > 0 && now.Sub(info.ModTime()) < time.Duration(r.OlderDays)*24*time.Hour {
		return false
	}
	if r.MinMB > 0 && float64(info.Size()) < r.MinMB*1024*1024 {
		return false
	}
	return true
}

var sortVar = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// sortDest : le dossier où va un fichier, selon la règle (variables
// {{année}}, {{mois}}, {{jour}}, {{ext}}, {{documents}}…, date du fichier).
func sortDest(base string, r SortRule, name string, mod time.Time) (string, error) {
	var bad error
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if ext == "" {
		ext = T("sans extension")
	}
	s := sortVar.ReplaceAllStringFunc(strings.TrimSpace(r.Folder), func(m string) string {
		k := strings.ToLower(strings.TrimSpace(sortVar.FindStringSubmatch(m)[1]))
		switch k {
		case "année", "annee", "year":
			return mod.Format("2006")
		case "mois", "month":
			return mod.Format("01")
		case "jour", "day":
			return mod.Format("02")
		case "ext", "extension":
			return ext
		}
		for key, kf := range map[string]string{"documents": "documents", "images": "pictures", "pictures": "pictures", "telechargements": "downloads",
			"téléchargements": "downloads", "downloads": "downloads", "bureau": "desktop", "desktop": "desktop", "musique": "music", "music": "music",
			"vidéos": "videos", "videos": "videos"} {
			if k == key {
				if p := plat.KnownFolder(kf); p != "" {
					return p
				}
			}
		}
		bad = fmt.Errorf(T("variable inconnue %s"), m)
		return ""
	})
	if bad != nil {
		return "", bad
	}
	if s == "" {
		return "", errors.New(T("dossier de destination vide"))
	}
	if filepath.IsAbs(s) || filepath.VolumeName(s) != "" {
		s = filepath.Clean(s)
		if strings.EqualFold(s, filepath.Clean(base)) {
			return "", errors.New(T("la destination est le dossier lui-même"))
		}
		return s, nil
	}
	out := base
	for _, seg := range strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\\' }) {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." || sanitizeFilename(seg) != seg {
			return "", fmt.Errorf(T("nom de dossier invalide « %s »"), seg)
		}
		out = filepath.Join(out, seg)
	}
	if out == base {
		return "", errors.New(T("dossier de destination vide"))
	}
	return out, nil
}

type Sorter struct {
	app     *App
	mu      sync.Mutex
	journal []SortMove
	path    string
	running map[string]bool
	daily   map[string]string // dossier → dernier jour rangé (2006-01-02)
}

type SortMove struct {
	From   string `json:"from"`
	To     string `json:"to"`
	At     int64  `json:"at"`
	Batch  string `json:"batch"`
	Folder string `json:"folder,omitempty"` // identifiant du dossier rangé
}

var partialExts = map[string]bool{
	".crdownload": true, ".part": true, ".partial": true, ".tmp": true, ".download": true, ".opdownload": true, ".!ut": true,
}

const sortMinAge = 20 * time.Second

func NewSorter(app *App) *Sorter {
	s := &Sorter{app: app, path: filepath.Join(app.store.dir, "rangement.json"), running: map[string]bool{}, daily: map[string]string{}}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.journal)
	}
	for i := range s.journal {
		if s.journal[i].Folder == "" {
			s.journal[i].Folder = "downloads" // journal d'avant les dossiers multiples
		}
	}
	if b, err := os.ReadFile(filepath.Join(app.store.dir, "rangement-jours.json")); err == nil {
		_ = json.Unmarshal(b, &s.daily)
	}
	return s
}

// Journal : les derniers déplacements d'un dossier ("" = tous).
func (s *Sorter) Journal(folder string, n int) []SortMove {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SortMove{}
	for _, m := range s.journal {
		if folder == "" || m.Folder == folder {
			out = append(out, m)
			if len(out) >= n {
				break
			}
		}
	}
	return out
}

func (s *Sorter) saveLocked() {
	if len(s.journal) > 2000 {
		s.journal = s.journal[:2000]
	}
	b, _ := json.Marshal(s.journal)
	_ = writeFileAtomic(s.path, b)
}

func (s *Sorter) folder(id string) (SortFolder, bool) {
	for _, f := range s.app.store.Config().SortFolders {
		if f.ID == id || (id != "" && strings.EqualFold(f.Name, id)) {
			return f, true
		}
	}
	return SortFolder{}, false
}

// Plan : ce que ranger le dossier ferait maintenant (rien n'est déplacé).
func (s *Sorter) Plan(f SortFolder, force bool) ([]SortMove, error) {
	dir := strings.TrimSpace(f.Dir)
	if dir == "" {
		return nil, errors.New(T("aucun dossier à ranger"))
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var out []SortMove
	taken := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		low := strings.ToLower(name)
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") || low == "desktop.ini" || low == "thumbs.db" || partialExts[filepath.Ext(low)] {
			continue
		}
		if s.app.exePath != "" && strings.EqualFold(filepath.Join(dir, name), s.app.exePath) {
			continue // ne jamais déplacer Declic lui-même
		}
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := e.Info()
		if err != nil || (!force && now.Sub(info.ModTime()) < sortMinAge) {
			continue
		}
		// Un téléchargement en cours a souvent son fichier .crdownload/.part à côté.
		if _, err := os.Stat(filepath.Join(dir, name+".crdownload")); err == nil {
			continue
		}
		for _, r := range f.Rules {
			if !r.matches(name, info, now) {
				continue
			}
			dest, err := sortDest(dir, r, name, info.ModTime())
			if err != nil {
				break // règle mal écrite : le fichier reste à sa place
			}
			to := uniquePath(dest, name)
			for taken[strings.ToLower(to)] { // deux fichiers vers le même nom (dossier absolu partagé)
				to = uniquePath(dest, strings.TrimSuffix(name, filepath.Ext(name))+" "+randomHex(2)+filepath.Ext(name))
			}
			taken[strings.ToLower(to)] = true
			out = append(out, SortMove{From: filepath.Join(dir, name), To: to, Folder: f.ID})
			break
		}
	}
	return out, nil
}

// moveNoOverwrite déplace sans jamais écraser ; d'un disque à l'autre, le
// fichier est copié puis l'original retiré seulement si la copie est complète.
func moveNoOverwrite(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return os.ErrExist
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	} else if filepath.VolumeName(from) == filepath.VolumeName(to) && !isCrossDevice(err) {
		return err
	}
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	if err := copyFile(from, to); err != nil {
		return err
	}
	if c, err := os.Stat(to); err != nil || c.Size() != st.Size() {
		_ = os.Remove(to)
		return errors.New(T("copie incomplète"))
	}
	if err := os.Remove(from); err != nil {
		_ = os.Remove(to) // l'original est verrouillé : on garde l'original, pas de doublon
		return err
	}
	return nil
}

func isCrossDevice(err error) bool {
	var le *os.LinkError
	if errors.As(err, &le) {
		msg := strings.ToLower(le.Err.Error())
		return strings.Contains(msg, "cross-device") || strings.Contains(msg, "different disk") || strings.Contains(msg, "not same device")
	}
	return false
}

// Run range un dossier ; il renvoie le nombre de fichiers déplacés.
func (s *Sorter) Run(id string, force bool) (int, error) {
	f, ok := s.folder(id)
	if !ok {
		return 0, fmt.Errorf(T("dossier à ranger introuvable « %s »"), id)
	}
	return s.runFolder(f, force)
}

func (s *Sorter) runFolder(f SortFolder, force bool) (int, error) {
	s.mu.Lock()
	if s.running[f.ID] {
		s.mu.Unlock()
		return 0, nil
	}
	s.running[f.ID] = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.running, f.ID); s.mu.Unlock() }()

	plan, err := s.Plan(f, force)
	if err != nil {
		return 0, err
	}
	batch := newID()
	var moves []SortMove
	for _, m := range plan {
		if err := os.MkdirAll(filepath.Dir(m.To), 0o755); err != nil {
			continue
		}
		if err := moveNoOverwrite(m.From, m.To); err != nil {
			continue // fichier ouvert ou verrouillé : on réessaiera
		}
		m.At, m.Batch = time.Now().UnixMilli(), batch
		moves = append(moves, m)
	}
	if len(moves) > 0 {
		s.mu.Lock()
		rev := make([]SortMove, len(moves)) // le plus récent en tête
		for i, m := range moves {
			rev[len(moves)-1-i] = m
		}
		s.journal = append(rev, s.journal...)
		s.saveLocked()
		s.mu.Unlock()
		logf("rangement « %s » : %d fichier(s) déplacé(s)", f.Name, len(moves))
	}
	return len(moves), nil
}

// RunAll range tous les dossiers actifs (étape « Ranger les dossiers »).
func (s *Sorter) RunAll(force bool) (int, error) {
	total := 0
	var errs []string
	for _, f := range s.app.store.Config().SortFolders {
		if f.Off {
			continue
		}
		n, err := s.runFolder(f, force)
		total += n
		if err != nil {
			errs = append(errs, f.Name+" : "+err.Error())
		}
	}
	if len(errs) > 0 && total == 0 {
		return 0, errors.New(strings.Join(errs, " ; "))
	}
	return total, nil
}

// Undo remet en place le dernier rangement d'un dossier ("" = le dernier, tous dossiers confondus).
func (s *Sorter) Undo(folder string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch := ""
	for _, m := range s.journal {
		if folder == "" || m.Folder == folder {
			batch = m.Batch
			break
		}
	}
	if batch == "" {
		return 0, errors.New(T("rien à annuler"))
	}
	n := 0
	kept := []SortMove{}
	for _, m := range s.journal {
		if m.Batch != batch {
			kept = append(kept, m)
			continue
		}
		if _, err := os.Stat(m.To); err != nil {
			continue // déplacé ou supprimé depuis : on l'oublie
		}
		dst := m.From
		if _, err := os.Stat(dst); err == nil {
			dst = uniquePath(filepath.Dir(m.From), filepath.Base(m.From))
		}
		if err := moveNoOverwrite(m.To, dst); err != nil {
			kept = append(kept, m)
			continue
		}
		n++
	}
	s.journal = kept
	s.saveLocked()
	return n, nil
}

// due : un dossier à ranger maintenant (dès l'arrivée, ou l'heure du jour passée).
func (s *Sorter) due(f SortFolder, now time.Time) bool {
	if f.Off {
		return false
	}
	switch f.When {
	case "arrival":
		return true
	case "daily":
		hm := f.Time
		if hm == "" {
			hm = "18:00"
		}
		at, err := time.ParseInLocation("15:04", hm, now.Location())
		if err != nil {
			return false
		}
		today := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
		s.mu.Lock()
		last := s.daily[f.ID]
		s.mu.Unlock()
		return !now.Before(today) && last != now.Format("2006-01-02")
	}
	return false
}

func (s *Sorter) tick(now time.Time) {
	cfg := s.app.store.Config()
	if !cfg.ModuleOn("sort") {
		return
	}
	for _, f := range cfg.SortFolders {
		if !s.due(f, now) {
			continue
		}
		n, err := s.runFolder(f, false)
		if f.When == "daily" && err == nil {
			s.mu.Lock()
			s.daily[f.ID] = now.Format("2006-01-02")
			b, _ := json.Marshal(s.daily)
			s.mu.Unlock()
			_ = writeFileAtomic(filepath.Join(s.app.store.dir, "rangement-jours.json"), b)
		}
		if n > 0 && cfg.NotifyRuns {
			plat.Notify(T("Rangement"), f.Name+" : "+plural(n, T("fichier rangé"), T("fichiers rangés")))
		}
	}
}

func (s *Sorter) Start() {
	safeGo("rangement", func() {
		tick := time.NewTicker(15 * time.Second)
		for now := range tick.C {
			s.tick(now)
		}
	})
}

// cleanSortFolders vérifie les dossiers à ranger envoyés par l'éditeur.
func cleanSortFolders(in []SortFolder) ([]SortFolder, error) {
	out := []SortFolder{}
	seen := map[string]bool{}
	for _, f := range in {
		f.Name = strings.TrimSpace(f.Name)
		f.Dir = strings.TrimSpace(f.Dir)
		if f.ID == "" || seen[f.ID] {
			f.ID = newID()
		}
		seen[f.ID] = true
		if f.Name == "" {
			f.Name = filepath.Base(f.Dir)
		}
		switch f.When {
		case "arrival", "daily":
		default:
			f.When = "manual"
		}
		if f.When == "daily" {
			if _, err := time.Parse("15:04", f.Time); err != nil {
				f.Time = "18:00"
			}
		} else {
			f.Time = ""
		}
		rules := []SortRule{}
		for _, r := range f.Rules {
			r.Folder = strings.TrimSpace(r.Folder)
			r.Name = strings.TrimSpace(r.Name)
			exts := []string{}
			for _, e := range r.Exts {
				if e = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(e)), "."); e != "" {
					exts = append(exts, e)
				}
			}
			r.Exts = exts
			if r.OlderDays < 0 {
				r.OlderDays = 0
			}
			if r.MinMB < 0 {
				r.MinMB = 0
			}
			if r.Folder == "" && !r.conditions() {
				continue // règle vide
			}
			rules = append(rules, r)
		}
		f.Rules = rules
		if len(out) >= 30 {
			break
		}
		out = append(out, f)
	}
	return out, nil
}

// sortTemplates : des dossiers tout prêts (leurs chemins sont ceux de ce PC).
func sortTemplates() []SortFolder {
	kf := func(k string) string {
		if plat == nil {
			return ""
		}
		return plat.KnownFolder(k)
	}
	pics := kf("pictures")
	var out []SortFolder
	if d := kf("downloads"); d != "" {
		out = append(out, SortFolder{ID: "tpl-downloads", Name: T("Téléchargements"), Dir: d, When: "arrival", Rules: localizedSortRules()})
	}
	if d := kf("desktop"); d != "" {
		out = append(out, SortFolder{ID: "tpl-desktop", Name: T("Bureau"), Dir: d, When: "manual", Rules: []SortRule{
			{Folder: T("Captures"), Name: T("Capture")},
			{Folder: T("Images"), Exts: extsOf("Images")},
			{Folder: T("Documents"), Exts: extsOf("Documents")},
			{Folder: T("Raccourcis d'applis"), Exts: []string{"lnk", "url"}},
		}})
	}
	if pics != "" {
		out = append(out, SortFolder{ID: "tpl-shots", Name: T("Captures d'écran par mois"), Dir: filepath.Join(pics, "Screenshots"), When: "daily", Time: "18:00", Rules: []SortRule{
			{Folder: "{{année}}/{{mois}}", Exts: []string{"png", "jpg", "jpeg"}},
		}})
	}
	if d := kf("downloads"); d != "" {
		out = append(out, SortFolder{ID: "tpl-old", Name: T("Archiver les vieux fichiers"), Dir: d, When: "manual", Rules: []SortRule{
			{Folder: T("Anciens") + "/{{année}}", OlderDays: 90},
		}})
		out = append(out, SortFolder{ID: "tpl-big", Name: T("Mettre de côté les gros fichiers"), Dir: d, When: "manual", Rules: []SortRule{
			{Folder: T("Gros fichiers"), MinMB: 500},
		}})
	}
	return out
}

func extsOf(group string) []string {
	for _, r := range defaultSortRules() {
		if r.Folder == group {
			return append([]string(nil), r.Exts...)
		}
	}
	return nil
}

// localizedSortRules : les règles par défaut, dossiers dans la langue de l'interface.
func localizedSortRules() []SortRule {
	rules := defaultSortRules()
	for i := range rules {
		rules[i].Folder = T(rules[i].Folder)
	}
	return rules
}

// migrateSortFolders : avant la 0.17, un seul dossier (Téléchargements).
func migrateSortFolders(c *Config) {
	if c.SortFolders != nil {
		return
	}
	when := "manual"
	if c.SortEnabled {
		when = "arrival"
	}
	rules := c.SortRules
	if rules == nil {
		rules = defaultSortRules()
	}
	dir := c.SortDir
	if dir == "" {
		dir = defaultDownloadsDir()
	}
	c.SortFolders = []SortFolder{{ID: "downloads", Name: T("Téléchargements"), Dir: dir, When: when, Rules: rules}}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
