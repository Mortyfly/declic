package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Mini-lanceur, façon Spotlight / Flow Launcher : une seule recherche pour
// les raccourcis Declic, les applis, les fichiers, les réglages de Windows,
// un calcul, le web, le presse-papier et les abréviations. Chaque résultat a
// ses actions (ouvrir en administrateur, ouvrir l'emplacement, raccourcis
// Declic qui s'appliquent au fichier, menu clic droit de Windows…).

// LItem : un résultat.
type LItem struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // shortcut, app, file, folder, calc, web, cmd, setting, clip, abbrev
	Title   string    `json:"title"`
	Sub     string    `json:"sub,omitempty"`
	Glyph   string    `json:"glyph,omitempty"`
	Color   string    `json:"color,omitempty"`
	Icon    bool      `json:"icon,omitempty"` // icône du système disponible (/api/launcher/icon)
	Actions []LAction `json:"actions"`
	target  string    // chemin, adresse, commande…
	extra   string
	alts    []string // sources d'icône, essayées dans l'ordre
	score   float64
}

// LAction : une action proposée sur un résultat.
type LAction struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Glyph string `json:"glyph,omitempty"`
	Keys  string `json:"keys,omitempty"`
}

// AppEntry : une appli installée (menu Démarrer ou Microsoft Store).
type AppEntry struct {
	Name   string `json:"name"`
	Target string `json:"target"`          // .lnk, .exe ou shell:AppsFolder\<id>
	Exe    string `json:"exe,omitempty"`   // fichier réel (pour « Ouvrir l'emplacement »)
	Icon   string `json:"icon,omitempty"`  // icône indiquée par le raccourci (.ico, .exe)
	Store  bool   `json:"store,omitempty"` // appli du Store : pas d'administrateur
}

type Launcher struct {
	app   *App
	files FileIndex

	mu       sync.Mutex
	items    map[string]*LItem // derniers résultats, par identifiant
	apps     []AppEntry
	appsAt   time.Time
	appsBusy bool
	use      map[string]launcherUse
	usePath  string
	recents  recentApps
	ctx      launchCtx // l'appli et le moment où la recherche a été ouverte
}

func NewLauncher(app *App) *Launcher {
	l := &Launcher{app: app, items: map[string]*LItem{}, use: map[string]launcherUse{}}
	if app != nil && app.store != nil {
		l.usePath = filepath.Join(app.store.dir, "lanceur.json")
		l.recents.load(app.store.dir)
		if b, err := os.ReadFile(l.usePath); err == nil {
			_ = json.Unmarshal(b, &l.use)
		}
	}
	return l
}

// launcherOpened : le lanceur a déjà été ouvert depuis le démarrage. Avant cela, et
// pendant les 10 premières minutes, la liste des applis se passe de PowerShell
// (Get-StartApps) : rien n'est lancé en arrière-plan juste après le démarrage.
var launcherOpened atomic.Bool

// launcherUsed : dernière ouverture ou recherche (ms). Sans elle, les fichiers
// ne sont pas relus en arrière-plan : la prochaine ouverture s'en charge.
var launcherUsed atomic.Int64

var startTime = time.Now()

// Start : premiers index en arrière-plan, puis rafraîchis régulièrement.
func (l *Launcher) Start() {
	go func() {
		time.Sleep(4 * time.Second)
		for {
			l.refreshApps()
			time.Sleep(30 * time.Minute)
		}
	}()
	go func() {
		time.Sleep(12 * time.Second)
		for {
			if l.filesOn() && (l.files.Stale(24*time.Hour) || time.Since(time.UnixMilli(launcherUsed.Load())) < time.Hour) {
				l.reindex()
			}
			time.Sleep(20 * time.Minute)
		}
	}()
}

func (l *Launcher) filesOn() bool { return !l.app.store.Config().LauncherNoFiles }

// roots : dossiers de l'utilisateur d'abord, puis ceux ajoutés, puis les
// disques entiers cochés (D:\, E:\…).
func (l *Launcher) roots() []string {
	cfg := l.app.store.Config()
	all := defaultIndexRoots()
	all = append(all, cfg.LauncherFolders...)
	all = append(all, cfg.LauncherDrives...)
	return cleanRoots(all)
}

func (l *Launcher) excludes() []string {
	var out []string
	for _, e := range l.app.store.Config().LauncherExclude {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, filepath.Clean(e))
		}
	}
	return out
}

// reindex refait l'index des fichiers (bloquant).
func (l *Launcher) reindex() { l.files.Rebuild(l.roots(), l.excludes()) }

func (l *Launcher) refreshApps() {
	l.mu.Lock()
	if l.appsBusy {
		l.mu.Unlock()
		return
	}
	l.appsBusy = true
	l.mu.Unlock()
	apps := plat.Apps()
	l.mu.Lock()
	if len(apps) > 0 || l.apps == nil {
		l.apps = apps
	}
	l.appsAt, l.appsBusy = time.Now(), false
	l.mu.Unlock()
}

// Opened : le lanceur vient de s'ouvrir ; on rafraîchit ce qui a vieilli.
func (l *Launcher) Opened() {
	l.noteContext()
	launcherUsed.Store(time.Now().UnixMilli())
	first := !launcherOpened.Swap(true) // première ouverture : ajouter les applis du Store
	l.mu.Lock()
	old := first || time.Since(l.appsAt) > 10*time.Minute
	l.mu.Unlock()
	if old {
		go l.refreshApps()
	}
	if l.filesOn() && l.files.Stale(10*time.Minute) {
		go l.reindex()
	}
}

// ---------------------------------------------------------------------------
// Correspondance du texte

// fold : minuscules sans accents (é → e), espaces gardés.
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if rep, ok := accentFold[r]; ok {
			b.WriteString(rep)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// textMatch : score d'un titre (et de mots-clés) pour la requête ; 0 = absent.
func textMatch(title, keywords string, words []string) float64 {
	t := fold(title)
	k := fold(keywords)
	tc := compact(t) // « wi-fi » → « wifi », « Visual Studio » → « visualstudio »
	score := 0.0
	var mask uint64 // lettres du titre, calculées au premier mot introuvable
	for _, w := range words {
		i := strings.Index(t, w)
		switch {
		case i == 0:
			score += 30
		case i > 0 && !isWordChar(rune(t[i-1])):
			score += 24
		case strings.HasPrefix(tc, compact(w)) && compact(w) != "":
			score += 28
		case i > 0:
			score += 10
		case k != "" && wordEquals(k, w):
			score += 26
		case k != "" && wordPrefix(k, w):
			score += 16
		default:
			if initials(t, w) {
				score += 18
				continue
			}
			if mask == 0 && fuzzyMayMatch(t, w) {
				mask = charMask(t)
			}
			f := fuzzyWord(t, mask, w)
			if f == 0 {
				return 0
			}
			score += f
		}
	}
	// Titre identique à la recherche (accents, espaces et tirets ignorés).
	if q := strings.Join(words, " "); t == q || tc == compact(q) {
		score += 40
	}
	return score - float64(utf8.RuneCountInString(t))/50
}

// compact : seulement les lettres et chiffres.
func compact(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isWordChar(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func wordEquals(s, w string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return !isWordChar(r) }) {
		if f == w {
			return true
		}
	}
	return false
}

func wordPrefix(s, w string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return !isWordChar(r) }) {
		if strings.HasPrefix(f, w) {
			return true
		}
	}
	return false
}

// initials : « vsc » trouve « Visual Studio Code ».
func initials(t, w string) bool {
	if len(w) < 2 {
		return false
	}
	var ini []rune
	for _, f := range strings.FieldsFunc(t, func(r rune) bool { return !isWordChar(r) }) {
		ini = append(ini, []rune(f)[0])
	}
	return len(ini) >= len(w) && strings.HasPrefix(string(ini), w)
}

// ---------------------------------------------------------------------------
// Recherche

type launcherQuery struct {
	raw   string
	q     string // sans préfixe
	words []string
	only  string // files, clip, web, calc ou ""
}

var queryPrefixes = map[string]string{"f": "files", "fichier": "files", "file": "files", "cb": "clip", "pp": "clip"}

func parseLauncherQuery(raw string) launcherQuery {
	lq := launcherQuery{raw: raw, q: strings.TrimSpace(raw)}
	if i := strings.IndexByte(lq.q, ' '); i > 0 {
		if only, ok := queryPrefixes[strings.ToLower(lq.q[:i])]; ok {
			lq.only, lq.q = only, strings.TrimSpace(lq.q[i+1:])
		}
	}
	if strings.HasPrefix(lq.q, "=") {
		lq.only, lq.q = "calc", strings.TrimSpace(lq.q[1:])
	} else if strings.HasPrefix(lq.q, "?") {
		lq.only, lq.q = "web", strings.TrimSpace(lq.q[1:])
	}
	lq.words = strings.Fields(fold(lq.q))
	return lq
}

// Search renvoie les résultats classés.
func (l *Launcher) Search(raw string) []*LItem {
	if !launcherOpened.Swap(true) {
		// Recherche venue d'ailleurs que du lanceur (téléphone, choix d'une appli dans
		// l'éditeur) avant sa première ouverture : charger aussi les applis du Store.
		go l.refreshApps()
	}
	lq := parseLauncherQuery(raw)
	if lq.q != "" {
		launcherUsed.Store(time.Now().UnixMilli())
	}
	var out []*LItem
	if lq.q == "" && lq.only == "" {
		return out
	}
	l.mu.Lock()
	apps := l.apps
	l.mu.Unlock()
	add := func(it *LItem) {
		it.score += l.useBoost(it.ID)
		out = append(out, it)
	}
	if lq.only == "" {
		for _, it := range l.searchExtensions(raw) {
			out = append(out, it)
		}
		for _, it := range l.searchShortcuts(lq) {
			add(it)
		}
		for _, it := range l.searchShortcutText(lq) {
			add(it)
		}
		if it := timerItem(lq.q); it != nil {
			out = append(out, it)
		}
		out = append(out, searchEmojis(lq.q)...)
		for _, it := range searchApps(apps, lq) {
			add(it)
		}
		for _, it := range searchCommands(lq) {
			add(it)
		}
		for _, it := range l.searchAbbrevs(lq) {
			add(it)
		}
	}
	if lq.only == "" || lq.only == "calc" {
		it := calcItem(lq.q)
		if it == nil {
			it = answerItem(lq.q)
		}
		if it != nil {
			add(it)
		}
	}
	if (lq.only == "" || lq.only == "files") && l.filesOn() && len(lq.words) > 0 {
		limit := 12
		if lq.only == "files" {
			limit = 40
		}
		// Les fichiers passent après les applis, jeux, réglages et raccourcis :
		// un fichier « NU » ne doit pas cacher l'appli Nuvio, ni un nom de
		// fichier qui contient « wifi » le réglage Wi-Fi.
		penalty := 40.0
		if lq.only == "files" {
			penalty = 0
		}
		// Un raccourci ou un exe trouvé dans les fichiers qui est déjà une
		// appli de la liste : une seule ligne, celle de l'appli.
		appKeys := map[string]bool{}
		for _, it := range out {
			if it.Kind == "app" {
				appKeys[strings.ToLower(it.target)] = true
				appKeys["exe:"+appKey(it.target, it.extra)] = true
			}
		}
		for _, h := range l.files.Search(lq.q, limit, freshEntries()) {
			if !h.dir && len(appKeys) > 0 && isAppFile(h.path, appKeys) {
				continue
			}
			add(fileItem(h.path, h.dir, h.score-penalty))
		}
	}
	if (lq.only == "" && len(lq.q) >= 3) || lq.only == "clip" {
		for _, it := range l.searchClips(lq) {
			add(it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	if lq.only == "" {
		// Recherche générale : 6 fichiers au plus (« f mot » pour tous les voir),
		// une liste courte pour que la recherche web reste à portée.
		var kept []*LItem
		files := 0
		for _, it := range out {
			if it.Kind == "file" || it.Kind == "folder" {
				if files >= 6 {
					continue
				}
				files++
			}
			kept = append(kept, it)
		}
		out = kept
		if len(out) > 18 {
			out = out[:18]
		}
	} else if len(out) > 40 {
		out = out[:40]
	}
	if it := webKeywordItem(lq.q, l.app.store.Config().WebKeywords); it != nil && (lq.only == "" || lq.only == "web") {
		out = append([]*LItem{it}, out...)
	} else if _, emoji := emojiQuery(lq.q); (lq.only == "" || lq.only == "web") && !(emoji && len(out) > 0) {
		web := webItems(lq.q)
		// Rien de vraiment pertinent : la recherche web passe en premier.
		if len(out) == 0 || out[0].score < 25 {
			out = append(web, out...)
		} else {
			out = append(out, web...)
		}
	}
	l.mu.Lock()
	if len(l.items) > 3000 {
		l.items = map[string]*LItem{}
	}
	for _, it := range out {
		l.items[it.ID] = it
	}
	l.mu.Unlock()
	return out
}

func (l *Launcher) item(id string) (*LItem, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	it, ok := l.items[id]
	return it, ok
}

// Raccourcis Declic.
func (l *Launcher) searchShortcuts(lq launcherQuery) []*LItem {
	var out []*LItem
	for _, sc := range l.app.store.List() {
		s := textMatch(sc.Name, "", lq.words)
		if s <= 0 {
			continue
		}
		out = append(out, &LItem{
			ID: "sc:" + sc.ID, Kind: "shortcut", Title: sc.Name, Sub: T("Raccourci Declic"),
			Glyph: sc.Glyph, Color: sc.Color, target: sc.ID, score: s + 14,
			Actions: []LAction{{ID: "open", Label: T("Lancer"), Glyph: "play", Keys: "Entrée"}, {ID: "edit", Label: T("Modifier dans Declic"), Glyph: "edit"}},
		})
	}
	return out
}

func appActions(a AppEntry) []LAction {
	acts := []LAction{{ID: "open", Label: T("Ouvrir"), Glyph: "play", Keys: "Entrée"}}
	if !a.Store {
		acts = append(acts, LAction{ID: "admin", Label: T("Exécuter en tant qu'administrateur"), Glyph: "lock", Keys: "Ctrl+Maj+Entrée"})
	}
	if a.Exe != "" || !a.Store {
		acts = append(acts, LAction{ID: "location", Label: T("Ouvrir l'emplacement du fichier"), Glyph: "folder", Keys: "Ctrl+Entrée"})
	}
	acts = append(acts, LAction{ID: "pin", Label: T("Épingler (créer une touche)"), Glyph: "star"})
	return append(acts, LAction{ID: "menu", Label: T("Plus d'options (menu Windows)"), Glyph: "settings", Keys: "Clic droit"})
}

var skipAppWords = []string{"uninstall", "désinstaller", "desinstaller", "deinstall", "readme", "lisez-moi", "release notes", "website", "site web"}

func searchApps(apps []AppEntry, lq launcherQuery) []*LItem {
	var out []*LItem
	for _, a := range apps {
		s := textMatch(a.Name, "", lq.words)
		if s <= 0 {
			continue
		}
		low := strings.ToLower(a.Name)
		for _, w := range skipAppWords {
			if strings.Contains(low, w) {
				s -= 25
			}
		}
		if s <= 0 {
			continue
		}
		sub := T("Application")
		if a.Store {
			sub = T("Application du Microsoft Store")
		}
		out = append(out, &LItem{ID: "app:" + strings.ToLower(a.Target), Kind: "app", Title: a.Name, Sub: sub, Glyph: "bolt", Icon: true,
			target: a.Target, extra: a.Exe, alts: iconSources(a), score: s + 12, Actions: appActions(a)})
	}
	return out
}

// iconSources : l'icône choisie par le raccourci d'abord (certains lanceurs de
// jeux pointent vers un programme commun, l'icône du jeu est à part), puis le
// raccourci lui-même, puis le programme.
func iconSources(a AppEntry) []string {
	var out []string
	for _, s := range []string{expandWinEnv(a.Icon), a.Target, a.Exe} {
		dup := false
		for _, x := range out {
			dup = dup || strings.EqualFold(x, s)
		}
		if s != "" && !dup {
			out = append(out, s)
		}
	}
	return out
}

func fileActions(path string, dir bool) []LAction {
	acts := []LAction{{ID: "open", Label: T("Ouvrir"), Glyph: "play", Keys: "Entrée"}}
	if !dir {
		acts = append(acts, LAction{ID: "openwith", Label: T("Ouvrir avec…"), Glyph: "document"})
		if e := strings.ToLower(filepath.Ext(path)); e == ".exe" || e == ".bat" || e == ".cmd" || e == ".msi" || e == ".lnk" || e == ".ps1" {
			acts = append(acts, LAction{ID: "admin", Label: T("Exécuter en tant qu'administrateur"), Glyph: "lock", Keys: "Ctrl+Maj+Entrée"})
		}
	}
	acts = append(acts,
		LAction{ID: "location", Label: T("Ouvrir l'emplacement du fichier"), Glyph: "folder", Keys: "Ctrl+Entrée"},
		LAction{ID: "copypath", Label: T("Copier le chemin"), Glyph: "copy", Keys: "Ctrl+Maj+C"},
	)
	if !dir {
		acts = append(acts, LAction{ID: "copyfile", Label: T("Copier le fichier"), Glyph: "paste"},
			LAction{ID: "phone", Label: T("Envoyer au téléphone"), Glyph: "phone"})
	}
	return append(acts, LAction{ID: "menu", Label: T("Plus d'options (menu Windows)"), Glyph: "settings", Keys: "Clic droit"})
}

func fileItem(path string, dir bool, score float64) *LItem {
	kind := "file"
	glyph := "document"
	if dir {
		kind, glyph = "folder", "folder"
	}
	title := filepath.Base(path)
	if !dir {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".lnk", ".url", ".appref-ms": // raccourcis (jeux Steam du Bureau…) : le nom seul
			title = strings.TrimSuffix(title, filepath.Ext(title))
		}
	}
	it := &LItem{ID: "file:" + strings.ToLower(path), Kind: kind, Title: title, Sub: shortPath(filepath.Dir(path)),
		Glyph: glyph, Icon: true, target: path, score: score, Actions: fileActions(path, dir)}
	if strings.EqualFold(filepath.Ext(path), ".lnk") { // raccourci sur le Bureau : l'icône de l'appli
		t, icon := lnkInfo(path)
		it.alts = iconSources(AppEntry{Target: path, Exe: expandWinEnv(t), Icon: icon})
	}
	return it
}

// shortPath : « C:\Users\Nom\Documents\Factures » → « Documents › Factures ».
func shortPath(p string) string {
	home, _ := os.UserHomeDir()
	if home != "" && isUnder(p, home) && len(p) > len(home) {
		rel := strings.TrimLeft(p[len(home):], `\/`)
		return strings.Join(strings.FieldsFunc(rel, func(r rune) bool { return r == '\\' || r == '/' }), " › ")
	}
	return p
}

// Abréviations : la requête est l'abréviation ou un mot de son texte.
func (l *Launcher) searchAbbrevs(lq launcherQuery) []*LItem {
	var out []*LItem
	for _, a := range l.app.store.Config().Abbrevs {
		s := 0.0
		if strings.HasPrefix(fold(a.Key), fold(lq.q)) {
			s = 40
		} else if len(lq.q) >= 3 {
			s = textMatch(a.Text, "", lq.words) / 2
		}
		if s <= 0 {
			continue
		}
		out = append(out, &LItem{ID: "ab:" + a.Key, Kind: "abbrev", Title: preview(strings.ReplaceAll(a.Text, "\n", " "), 90),
			Sub: T("Abréviation") + " " + a.Key, Glyph: "edit", target: a.Text, score: s,
			Actions: []LAction{{ID: "paste", Label: T("Coller dans l'appli"), Glyph: "paste", Keys: "Entrée"}, {ID: "copy", Label: T("Copier"), Glyph: "copy", Keys: "Ctrl+C"}}})
	}
	return out
}

// Presse-papier : « cb mot » cherche dans l'historique.
func (l *Launcher) searchClips(lq launcherQuery) []*LItem {
	if l.app.clips == nil || !l.app.store.Config().ClipOn() {
		return nil
	}
	var out []*LItem
	limit := 3
	if lq.only == "clip" {
		limit = 30
	}
	for _, e := range l.app.clips.List() {
		if len(out) >= limit {
			break
		}
		s := 1.0
		if len(lq.words) > 0 {
			f := fold(e.Text)
			for _, w := range lq.words {
				if !strings.Contains(f, w) {
					s = 0
					break
				}
			}
		}
		if s <= 0 {
			continue
		}
		if lq.only != "clip" {
			s = -5
		}
		out = append(out, &LItem{ID: "clip:" + e.ID, Kind: "clip", Title: preview(strings.Join(strings.Fields(e.Text), " "), 100),
			Sub: T("Presse-papier") + " · " + agoFR(e.At), Glyph: "paste", target: e.Text, score: s,
			Actions: []LAction{{ID: "paste", Label: T("Coller dans l'appli"), Glyph: "paste", Keys: "Entrée"}, {ID: "copy", Label: T("Copier"), Glyph: "copy", Keys: "Ctrl+C"}}})
	}
	return out
}

func agoFR(at int64) string {
	t := time.Unix(at/1000, 0)
	if at < 1e12 {
		t = time.Unix(at, 0)
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return T("à l'instant")
	case d < time.Hour:
		return strings.Replace(T("il y a {} min"), "{}", strconv.Itoa(int(d.Minutes())), 1)
	case d < 24*time.Hour:
		return strings.Replace(T("il y a {} h"), "{}", strconv.Itoa(int(d.Hours())), 1)
	}
	return t.Format("02/01")
}

// ---------------------------------------------------------------------------
// Commandes et réglages de Windows

type launcherCmd struct {
	id, title, keywords, glyph, target string
	confirm                            bool
}

var launcherCmds = []launcherCmd{
	{"lock", "Verrouiller le PC", "lock verrouiller ecran session", "lock", "", false},
	{"sleep", "Mettre en veille", "sleep veille suspendre", "power", "", false},
	{"screenoff", "Éteindre l'écran", "screen off ecran moniteur", "brightness", "", false},
	{"shutdown", "Éteindre le PC", "shutdown arreter eteindre", "power", "", true},
	{"restart", "Redémarrer le PC", "restart reboot redemarrer", "refresh", "", true},
	{"logoff", "Se déconnecter", "logoff logout sign out deconnexion fermer session", "people", "", true},
	{"undorun", "Annuler le dernier raccourci", "undo annuler defaire revenir arriere raccourci", "refresh", "", false},
	{"savescene", "Enregistrer la scène de bureau", "scene bureau fenetres disposition layout workspace enregistrer", "home", "", false},
	{"gestures", "Enregistrer mes gestes", "enregistrer gestes macro record clics touches automatiser", "record", "", false},
	{"basket", "Mettre la copie dans le bac", "bac ingredients panier ajouter copie basket shelf", "paste", "", false},
	{"emptytrash", "Vider la Corbeille", "corbeille recycle bin empty trash", "delete", "", true},
	{"declic", "Ouvrir Declic", "declic editeur editor", "bolt", "", false},
	{"clip", "Historique du presse-papier", "clipboard historique presse papier", "paste", "", false},
	{"stopruns", "Arrêter les raccourcis en cours", "stop arreter annuler raccourci cancel shortcut", "delete", "", false},
}

var launcherSettings = []launcherCmd{
	{"wifi", "Wi-Fi", "wifi reseau network internet sans fil", "wifi", "ms-settings:network-wifi", false},
	{"bt", "Bluetooth et appareils", "bluetooth appareils devices casque souris", "bluetooth", "ms-settings:bluetooth", false},
	{"display", "Écran", "display ecran affichage resolution luminosite brightness", "brightness", "ms-settings:display", false},
	{"night", "Éclairage nocturne", "night light eclairage nocturne lumiere bleue", "brightness", "ms-settings:nightlight", false},
	{"sound", "Son", "sound son audio volume micro haut-parleurs", "volume", "ms-settings:sound", false},
	{"notif", "Notifications", "notifications ne pas deranger focus", "chat", "ms-settings:notifications", false},
	{"power", "Alimentation et batterie", "power battery batterie alimentation energie veille", "power", "ms-settings:powersleep", false},
	{"storage", "Stockage", "storage stockage disque espace", "save", "ms-settings:storagesense", false},
	{"apps", "Applications installées", "apps programmes desinstaller uninstall installed", "settings", "ms-settings:appsfeatures", false},
	{"defapps", "Applications par défaut", "default apps applications par defaut navigateur", "settings", "ms-settings:defaultapps", false},
	{"startup", "Applications au démarrage", "startup demarrage autostart", "settings", "ms-settings:startupapps", false},
	{"bg", "Fond d'écran", "wallpaper background fond ecran arriere-plan", "brightness", "ms-settings:personalization-background", false},
	{"colors", "Couleurs et mode sombre", "colors couleurs sombre dark mode clair theme", "brightness", "ms-settings:colors", false},
	{"taskbar", "Barre des tâches", "taskbar barre des taches", "settings", "ms-settings:taskbar", false},
	{"mouse", "Souris et pavé tactile", "mouse souris touchpad pave tactile", "settings", "ms-settings:mousetouchpad", false},
	{"lang", "Langue et clavier", "language langue clavier keyboard region", "globe", "ms-settings:regionlanguage", false},
	{"date", "Date et heure", "date heure time horloge fuseau", "calendar", "ms-settings:dateandtime", false},
	{"update", "Windows Update", "update mise a jour windows update", "sync", "ms-settings:windowsupdate", false},
	{"privacy", "Confidentialité et sécurité", "privacy confidentialite securite permissions camera micro", "lock", "ms-settings:privacy", false},
	{"account", "Comptes", "account compte utilisateur mot de passe", "people", "ms-settings:yourinfo", false},
	{"printers", "Imprimantes", "printers imprimante scanner", "print", "ms-settings:printers", false},
	{"vpn", "VPN", "vpn reseau", "lock", "ms-settings:network-vpn", false},
	{"airplane", "Mode Avion", "airplane avion", "airplane", "ms-settings:network-airplanemode", false},
	{"hotspot", "Point d'accès mobile", "hotspot partage connexion point acces", "wifi", "ms-settings:network-mobilehotspot", false},
	{"about", "Informations système", "about a propos systeme pc nom specs", "settings", "ms-settings:about", false},
	{"winsettings", "Paramètres Windows", "parametres settings reglages windows", "settings", "ms-settings:", false},
	{"taskmgr", "Gestionnaire des tâches", "task manager gestionnaire taches processus", "settings", "taskmgr.exe", false},
	{"control", "Panneau de configuration", "control panel panneau configuration", "settings", "control.exe", false},
	{"devmgmt", "Gestionnaire de périphériques", "device manager peripheriques pilotes drivers", "settings", "devmgmt.msc", false},
}

func searchCommands(lq launcherQuery) []*LItem {
	var out []*LItem
	for _, c := range launcherCmds {
		s := textMatch(T(c.title), c.keywords, lq.words)
		if s <= 0 {
			continue
		}
		acts := []LAction{{ID: "open", Label: T("Exécuter"), Glyph: "play", Keys: "Entrée"}}
		out = append(out, &LItem{ID: "cmd:" + c.id, Kind: "cmd", Title: T(c.title), Sub: T("Commande"), Glyph: c.glyph,
			target: c.id, extra: map[bool]string{true: "confirm"}[c.confirm], score: s + 4, Actions: acts})
	}
	for _, c := range launcherSettings {
		s := textMatch(T(c.title), c.keywords, lq.words)
		if s <= 0 {
			continue
		}
		out = append(out, &LItem{ID: "set:" + c.id, Kind: "setting", Title: T(c.title), Sub: T("Paramètres Windows"), Glyph: c.glyph,
			target: c.target, score: s + 3, Actions: []LAction{{ID: "open", Label: T("Ouvrir"), Glyph: "play", Keys: "Entrée"}}})
	}
	return out
}

// ---------------------------------------------------------------------------
// Calcul et conversions

var calcLike = regexp.MustCompile(`^[\d\s.,+\-*/×÷%^()]+$`)

func calcItem(q string) *LItem {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	if it := convertItem(q); it != nil {
		return it
	}
	if !calcLike.MatchString(q) || !strings.ContainsAny(q, "+-*/×÷%^") || !strings.ContainsAny(q, "0123456789") {
		return nil
	}
	expr := q
	// « 1 234,5 » : virgule décimale à la française.
	if !strings.Contains(expr, ".") {
		expr = strings.ReplaceAll(expr, ",", ".")
	} else {
		expr = strings.ReplaceAll(expr, ",", "")
	}
	v, err := evalExpr(expr)
	if err != nil {
		return nil
	}
	res := formatCalc(v)
	return &LItem{ID: "calc", Kind: "calc", Title: res, Sub: q + " = " + res + " · " + T("Entrée copie le résultat"), Glyph: "code",
		target: res, score: 100, Actions: []LAction{{ID: "copy", Label: T("Copier le résultat"), Glyph: "copy", Keys: "Entrée"}}}
}

func formatCalc(v float64) string {
	if math.Abs(v) >= 1e15 || (v != 0 && math.Abs(v) < 1e-9) {
		return strconv.FormatFloat(v, 'g', 10, 64)
	}
	s := strconv.FormatFloat(math.Round(v*1e10)/1e10, 'f', -1, 64)
	if currentLang() == "fr" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

type unitDef struct {
	dim    string
	factor float64 // vers l'unité de base
}

var units = map[string]unitDef{
	"mm": {"len", 0.001}, "cm": {"len", 0.01}, "m": {"len", 1}, "km": {"len", 1000},
	"in": {"len", 0.0254}, "pouce": {"len", 0.0254}, "pouces": {"len", 0.0254}, "ft": {"len", 0.3048}, "pied": {"len", 0.3048}, "pieds": {"len", 0.3048},
	"µm": {"len", 1e-6}, "dm": {"len", 0.1}, "mètre": {"len", 1}, "mètres": {"len", 1}, "inch": {"len", 0.0254}, "inches": {"len", 0.0254}, "feet": {"len", 0.3048},
	"m²": {"area", 1}, "m2": {"area", 1}, "km²": {"area", 1e6}, "km2": {"area", 1e6}, "cm²": {"area", 1e-4}, "cm2": {"area", 1e-4}, "ha": {"area", 1e4}, "hectare": {"area", 1e4}, "hectares": {"area", 1e4}, "are": {"area", 100}, "acre": {"area", 4046.8564224}, "acres": {"area", 4046.8564224}, "ft²": {"area", 0.09290304}, "ft2": {"area", 0.09290304},
	"dl": {"vol", 0.1}, "m³": {"vol", 1000}, "m3": {"vol", 1000}, "cup": {"vol", 0.2365882365}, "cups": {"vol", 0.2365882365}, "floz": {"vol", 0.0295735295625}, "tasse": {"vol", 0.25}, "tasses": {"vol", 0.25},
	"bar": {"pres", 1e5}, "psi": {"pres", 6894.757293168}, "hpa": {"pres", 100}, "atm": {"pres", 101325}, "pa": {"pres", 1},
	"kj": {"energy", 1000}, "cal": {"energy", 4.184}, "kcal": {"energy", 4184}, "wh": {"energy", 3600}, "kwh": {"energy", 3.6e6},
	"w": {"power", 1}, "kw": {"power", 1000}, "ch": {"power", 735.49875}, "cv": {"power", 735.49875}, "hp": {"power", 745.699872},
	"kio": {"data", 1024}, "mio": {"data", 1 << 20}, "gio": {"data", 1 << 30}, "tio": {"data", 1 << 40}, "kib": {"data", 1024}, "mib": {"data", 1 << 20}, "gib": {"data", 1 << 30}, "tib": {"data", 1 << 40},
	"yd": {"len", 0.9144}, "mi": {"len", 1609.344}, "mile": {"len", 1609.344}, "miles": {"len", 1609.344},
	"mg": {"mass", 0.001}, "g": {"mass", 1}, "kg": {"mass", 1000}, "t": {"mass", 1e6}, "oz": {"mass", 28.349523125}, "lb": {"mass", 453.59237}, "lbs": {"mass", 453.59237},
	"ml": {"vol", 0.001}, "cl": {"vol", 0.01}, "l": {"vol", 1}, "gal": {"vol", 3.785411784},
	"o": {"data", 1}, "ko": {"data", 1e3}, "mo": {"data", 1e6}, "go": {"data", 1e9}, "to": {"data", 1e12},
	"b": {"data", 1}, "kb": {"data", 1e3}, "mb": {"data", 1e6}, "gb": {"data", 1e9}, "tb": {"data", 1e12},
	"s": {"time", 1}, "sec": {"time", 1}, "min": {"time", 60}, "h": {"time", 3600}, "j": {"time", 86400}, "jours": {"time", 86400}, "d": {"time", 86400}, "days": {"time", 86400},
	"kmh": {"speed", 1 / 3.6}, "km/h": {"speed", 1 / 3.6}, "mph": {"speed", 0.44704}, "m/s": {"speed", 1}, "noeuds": {"speed", 0.514444}, "kn": {"speed", 0.514444},
	"c": {"temp", 0}, "°c": {"temp", 0}, "f": {"temp", 0}, "°f": {"temp", 0}, "k": {"temp", 0},
}

var convertRe = regexp.MustCompile(`^(-?[\d.,]+)\s*([\pL°/]+[²³23]?)\s+(?:en|in|to|vers|->|→)\s+([\pL°/]+[²³23]?)$`)

func convertItem(q string) *LItem {
	m := convertRe.FindStringSubmatch(strings.TrimSpace(q))
	if m == nil {
		return nil
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if err != nil {
		return nil
	}
	from, to := strings.ToLower(m[2]), strings.ToLower(m[3])
	uf, ok1 := units[from]
	ut, ok2 := units[to]
	if !ok1 || !ok2 || uf.dim != ut.dim {
		return nil
	}
	var r float64
	if uf.dim == "temp" {
		c := v
		switch strings.TrimPrefix(from, "°") {
		case "f":
			c = (v - 32) * 5 / 9
		case "k":
			c = v - 273.15
		}
		switch strings.TrimPrefix(to, "°") {
		case "f":
			r = c*9/5 + 32
		case "k":
			r = c + 273.15
		default:
			r = c
		}
	} else {
		r = v * uf.factor / ut.factor
	}
	res := formatCalc(math.Round(r*1e6)/1e6) + " " + m[3]
	return &LItem{ID: "calc", Kind: "calc", Title: res, Sub: q + " · " + T("Entrée copie le résultat"), Glyph: "code",
		target: formatCalc(math.Round(r*1e6) / 1e6), score: 100, Actions: []LAction{{ID: "copy", Label: T("Copier le résultat"), Glyph: "copy", Keys: "Entrée"}}}
}

// ---------------------------------------------------------------------------
// Web

var looksURL = regexp.MustCompile(`^(https?://)?[\w-]+(\.[\w-]+)+(:\d+)?(/\S*)?$`)

var webPrefixes = []struct{ key, name, url string }{
	{"yt", "YouTube", "https://www.youtube.com/results?search_query="},
	{"w", "Wikipédia", "https://{lang}.wikipedia.org/w/index.php?search="},
	{"maps", "Google Maps", "https://www.google.com/maps/search/"},
	{"img", "Google Images", "https://www.google.com/search?tbm=isch&q="},
	{"tr", "Google Traduction", "https://translate.google.com/?sl=auto&op=translate&text="},
	{"gh", "GitHub", "https://github.com/search?q="},
}

func webItems(q string) []*LItem {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	var out []*LItem
	mk := func(id, title, u string) *LItem {
		return &LItem{ID: "web:" + id, Kind: "web", Title: title, Sub: T("Web"), Glyph: "globe", target: u,
			Actions: []LAction{{ID: "open", Label: T("Ouvrir dans le navigateur"), Glyph: "globe", Keys: "Entrée"}, {ID: "copy", Label: T("Copier l'adresse"), Glyph: "copy"}}}
	}
	if !strings.Contains(q, " ") && looksURL.MatchString(q) && !calcLike.MatchString(q) {
		u := q
		if !strings.HasPrefix(u, "http") {
			u = "https://" + u
		}
		it := mk("url", strings.Replace(T("Ouvrir {}"), "{}", u, 1), u)
		it.score = 90
		out = append(out, it)
	}
	lang := currentLang()
	if i := strings.IndexByte(q, ' '); i > 0 {
		for _, p := range webPrefixes {
			if strings.EqualFold(q[:i], p.key) {
				rest := strings.TrimSpace(q[i+1:])
				u := strings.Replace(p.url, "{lang}", lang, 1) + url.QueryEscape(rest)
				out = append([]*LItem{mk(p.key, strings.NewReplacer("{1}", rest, "{2}", p.name).Replace(T("Rechercher « {1} » sur {2}")), u)}, out...)
				return out
			}
		}
	}
	out = append(out, mk("google", strings.NewReplacer("{1}", q, "{2}", "Google").Replace(T("Rechercher « {1} » sur {2}")), "https://www.google.com/search?q="+url.QueryEscape(q)))
	return out
}

// ---------------------------------------------------------------------------
// Exécution

func (l *Launcher) Run(id, action string) (string, error) {
	it, ok := l.item(id)
	if !ok {
		return "", errors.New(T("résultat expiré : relancer la recherche"))
	}
	if action == "" {
		action = "open"
	}
	if action == "open" || action == "admin" || action == "paste" {
		l.noteUse(it.ID)
	}
	switch it.Kind {
	case "ext", "exthint":
		return "", errors.New(T("à envoyer depuis le mini-lanceur"))
	case "shortcut":
		sc, ok := l.app.store.Get(it.target)
		if !ok {
			return "", errors.New(T("raccourci introuvable"))
		}
		if action == "edit" {
			plat.OpenEditorWindow(l.app.editorURL() + "#shortcuts/" + sc.ID)
			return "", nil
		}
		if it.extra != "" { // texte tapé après son nom
			go l.app.engine.Run(sc, it.extra, "recherche (texte)")
			return "", nil
		}
		go l.app.engine.Run(sc, "", "recherche")
		return "", nil
	case "timer":
		return l.startTimer(it.target)
	case "app":
		if action == "open" || action == "admin" {
			l.recents.note(RecentApp{Name: it.Title, Target: it.target, Exe: it.extra, Icon: firstOr(it.alts), Store: strings.HasPrefix(strings.ToLower(it.target), "shell:")})
		}
		switch action {
		case "pin":
			sc, created, err := l.PinApp(it.ID)
			if err != nil {
				return "", err
			}
			return pinMessage(sc, created), nil
		case "admin":
			return "", plat.OpenAdmin(it.target, "")
		case "location":
			p := it.extra
			if p == "" {
				p = it.target
			}
			plat.Reveal(p)
			return "", nil
		}
		return "", plat.Open(it.target, "")
	case "file", "folder":
		return l.runFile(it, action)
	case "calc":
		return it.target, plat.ClipboardSet(it.target)
	case "web":
		if action == "copy" {
			return "", plat.ClipboardSet(it.target)
		}
		return "", plat.Open(it.target, "")
	case "setting":
		return "", plat.Open(it.target, "")
	case "cmd":
		return l.runCmd(it.target)
	case "clip", "abbrev", "emoji":
		text := it.target
		if it.Kind == "abbrev" {
			text = l.app.expandAbbrev(text)
		}
		if action == "copy" {
			return "", plat.ClipboardSet(text)
		}
		go pasteText(text)
		return "", nil
	}
	return "", errors.New(T("action inconnue"))
}

// pasteText colle un texte dans l'appli revenue au premier plan.
func pasteText(text string) {
	time.Sleep(200 * time.Millisecond) // le lanceur se cache
	_ = pasteOver(text, true)
}

// isAppFile : ce fichier (raccourci, exe) lance une appli déjà dans les résultats.
func isAppFile(p string, appKeys map[string]bool) bool {
	if appKeys[strings.ToLower(p)] {
		return true
	}
	exe := ""
	switch strings.ToLower(filepath.Ext(p)) {
	case ".exe":
		exe = p
	case ".lnk":
		exe = expandWinEnv(lnkTarget(p))
	default:
		return false
	}
	return exe != "" && appKeys["exe:"+appKey(p, exe)]
}

// noteLaunchedFile : un programme ou un raccourci ouvert depuis les fichiers
// (raccourci du Bureau…) compte parmi les applis récentes.
func (l *Launcher) noteLaunchedFile(p string) {
	ext := strings.ToLower(filepath.Ext(p))
	exe := ""
	switch ext {
	case ".exe":
		exe = p
	case ".lnk":
		exe = expandWinEnv(lnkTarget(p))
		if !strings.EqualFold(filepath.Ext(exe), ".exe") {
			return // raccourci vers un document ou un dossier : pas une appli
		}
	case ".url": // lien Steam, Epic… oui ; simple site web, non
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		for _, ln := range strings.Split(string(b), "\n") {
			if u := strings.ToLower(strings.TrimSpace(ln)); strings.HasPrefix(u, "url=") &&
				(strings.HasPrefix(u, "url=http:") || strings.HasPrefix(u, "url=https:") || strings.HasPrefix(u, "url=file:")) {
				return
			}
		}
	case ".appref-ms":
	default:
		return
	}
	l.recents.note(RecentApp{Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)), Target: p, Exe: exe})
}

func (l *Launcher) runFile(it *LItem, action string) (string, error) {
	p := it.target
	if _, err := os.Stat(p); err != nil {
		return "", errors.New(T("ce fichier n'existe plus"))
	}
	if (action == "open" || action == "admin") && it.extra == "" {
		l.noteLaunchedFile(p)
	}
	switch action {
	case "open":
		if it.extra != "" { // fichier récent d'une appli : ouvert avec elle
			return "", plat.Open(it.extra, `"`+p+`"`)
		}
		return "", plat.Open(p, "")
	case "openwith":
		return "", plat.ShellVerb("openas", p)
	case "admin":
		return "", plat.OpenAdmin(p, "")
	case "location":
		plat.Reveal(p)
		return "", nil
	case "copypath":
		return p, plat.ClipboardSet(p)
	case "copyfile":
		return "", plat.ClipboardSetFiles([]string{p})
	case "phone":
		if l.app.outbox == nil {
			return "", errors.New(T("envoi indisponible"))
		}
		item, err := l.app.outbox.AddFile(p)
		if err != nil {
			return "", err
		}
		l.app.notifyPhone([]OutItem{item}, true)
		return T("Envoyé au téléphone : rubrique « Reçu du PC »."), nil
	}
	if strings.HasPrefix(action, "sc:") {
		sc, ok := l.app.store.Get(strings.TrimPrefix(action, "sc:"))
		if !ok {
			return "", errors.New(T("raccourci introuvable"))
		}
		go l.app.engine.Run(sc, p, "recherche")
		return "", nil
	}
	return "", errors.New(T("action inconnue"))
}

func (l *Launcher) runCmd(id string) (string, error) {
	switch id {
	case "declic":
		plat.OpenEditorWindow(l.app.editorURL())
		return "", nil
	case "clip":
		plat.OpenEditorWindow(l.app.editorURL() + "#clipboard")
		return "", nil
	case "stopruns":
		n := l.app.engine.StopRuns("", 0)
		if n == 0 {
			return T("Aucun raccourci en cours."), nil
		}
		return plural(n, T("raccourci arrêté"), T("raccourcis arrêtés")), nil
	case "gestures":
		return "", l.app.startGestures("")
	case "basket":
		if _, err := l.app.basketFromClipboard(); err != nil {
			return "", err
		}
		plat.ShowPopup(l.app.editorURL() + "basket")
		return "", nil
	case "savescene":
		sc, err := l.app.newSceneShortcut("")
		if err != nil {
			return "", err
		}
		msg := strings.Replace(T("« {} » est dans les raccourcis : le lancer remet ce bureau en place."), "{}", sc.Name, 1)
		plat.Notify(T("Scène de bureau enregistrée"), msg)
		return msg, nil
	case "undorun":
		name, n, err := l.app.engine.Undo(0)
		if n == 0 && err != nil {
			return "", err
		}
		msg := strings.NewReplacer("{1}", name, "{2}", strconv.Itoa(n)).Replace(T("« {1} » annulé : {2} changement(s)."))
		plat.Notify(T("Raccourci annulé"), msg)
		return msg, nil
	case "emptytrash":
		return "", plat.EmptyTrash()
	}
	return "", plat.System(id)
}

// fileShortcuts : les raccourcis Declic proposés au clic droit sur ce fichier.
func (l *Launcher) fileShortcuts(path string, dir bool) []LAction {
	ext := strings.ToLower(filepath.Ext(path))
	var out []LAction
	for _, e := range l.app.menuEntries() {
		match := false
		for _, t := range e.Targets {
			if t == "*" && !dir || t == "Directory" && dir || t == ext && !dir {
				match = true
				break
			}
		}
		if match {
			glyph := "bolt"
			if sc, ok := l.app.store.Get(e.ID); ok {
				glyph = sc.Glyph
			}
			out = append(out, LAction{ID: "sc:" + e.ID, Label: e.Name, Glyph: glyph})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Routes

func (l *Launcher) routes(api *http.ServeMux) {
	l.extRoutes(api)
	api.HandleFunc("GET /api/launcher/search", func(w http.ResponseWriter, r *http.Request) {
		res := l.Search(r.URL.Query().Get("q"))
		for _, it := range res {
			if it.Kind == "file" || it.Kind == "folder" {
				// Les raccourcis Declic du clic droit, avant « Plus d'options ».
				if sc := l.fileShortcuts(it.target, it.Kind == "folder"); len(sc) > 0 {
					n := len(it.Actions)
					acts := append([]LAction{}, it.Actions[:n-1]...)
					acts = append(acts, sc...)
					it.Actions = append(acts, it.Actions[n-1])
				}
			}
		}
		writeJSON(w, 200, map[string]any{"q": r.URL.Query().Get("q"), "items": res})
	})
	api.HandleFunc("GET /api/launcher/recents", func(w http.ResponseWriter, r *http.Request) {
		// Suggestions selon le contexte (appli active, heure, habitudes), puis applis récentes.
		writeJSON(w, 200, l.Suggestions(10))
	})
	// Fichiers récents d'une appli (« word » puis Tab).
	api.HandleFunc("GET /api/launcher/appfiles", func(w http.ResponseWriter, r *http.Request) {
		items, err := l.AppFiles(r.URL.Query().Get("id"), 15)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if items == nil {
			items = []*LItem{}
		}
		writeJSON(w, 200, items)
	})
	api.HandleFunc("POST /api/launcher/pin", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ ID string }
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		sc, created, err := l.PinApp(body.ID)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"shortcut": sc, "created": created, "message": pinMessage(sc, created)})
	})
	api.HandleFunc("POST /api/palette", func(w http.ResponseWriter, r *http.Request) {
		go plat.ShowPalette(l.app.editorURL() + "palette")
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/launcher/opened", func(w http.ResponseWriter, r *http.Request) {
		l.Opened()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/launcher/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ ID, Action string }
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		msg, err := l.Run(body.ID, body.Action)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"message": msg})
	})
	api.HandleFunc("POST /api/launcher/menu", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID   string
			X, Y int
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		it, ok := l.item(body.ID)
		if !ok || (it.Kind != "file" && it.Kind != "folder" && it.Kind != "app") {
			writeErr(w, 400, T("pas de menu pour ce résultat"))
			return
		}
		done, err := plat.ShellMenu(it.target, body.X, body.Y)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if done {
			l.noteUse(it.ID)
		}
		writeJSON(w, 200, map[string]bool{"done": done})
	})
	// Choisir une appli, un fichier ou un dossier pour un champ d'étape.
	api.HandleFunc("GET /api/pick", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, l.Pick(r.URL.Query().Get("kind"), r.URL.Query().Get("q")))
	})
	api.HandleFunc("GET /api/launcher/icon", func(w http.ResponseWriter, r *http.Request) {
		it, ok := l.item(r.URL.Query().Get("id"))
		if !ok || !it.Icon {
			http.NotFound(w, r)
			return
		}
		sources := it.alts
		if len(sources) == 0 {
			sources = []string{it.target}
		}
		var png []byte
		var err error
		for _, src := range sources {
			if png, err = launcherIcon(src, iconSize(r)); err == nil && len(png) > 0 {
				break
			}
		}
		if err != nil || len(png) == 0 {
			iconFailOnce(it.Title, sources, err)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=600")
		_, _ = w.Write(png)
	})
	api.HandleFunc("GET /api/launcher/status", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		n := len(l.apps)
		l.mu.Unlock()
		writeJSON(w, 200, map[string]any{"files": l.files.Status(), "apps": n, "defaultRoots": defaultIndexRoots(), "drives": plat.Drives()})
	})
	api.HandleFunc("POST /api/launcher/pickfolder", func(w http.ResponseWriter, r *http.Request) {
		paths, ok, err := plat.ChooseFile(r.Context(), T("Choisir un dossier à ajouter à la recherche"), "folder", "")
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		path := ""
		if ok && len(paths) > 0 {
			path = paths[0]
		}
		writeJSON(w, 200, map[string]string{"path": path})
	})
	api.HandleFunc("POST /api/pickpath", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Folder bool }
		_ = readJSON(r, &body)
		mode, prompt := "file", T("Choisir un fichier")
		if body.Folder {
			mode, prompt = "folder", T("Choisir un dossier")
		}
		paths, ok, err := plat.ChooseFile(r.Context(), prompt, mode, "")
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		path := ""
		if ok && len(paths) > 0 {
			path = paths[0]
		}
		writeJSON(w, 200, map[string]string{"path": path})
	})
	api.HandleFunc("POST /api/launcher/reindex", func(w http.ResponseWriter, r *http.Request) {
		go l.reindex()
		go l.refreshApps()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// Icônes : une par extension pour les fichiers ordinaires, une par fichier
// pour les programmes et raccourcis (chacun a la sienne).
// Le cache garde au plus iconCacheMax octets ; les plus anciennes icônes
// partent d'abord (elles se relisent vite si on les redemande).
const iconCacheMax = 8 << 20

var (
	iconMu    sync.Mutex
	iconCache = map[string][]byte{}
	iconOrder []string // ordre d'arrivée dans le cache
	iconBytes int
)

// iconSize : taille demandée (?s=), pour des icônes nettes sur les écrans
// haute densité ; 64 par défaut.
func iconSize(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("s"))
	switch {
	case n <= 0:
		return 64
	case n <= 32:
		return 32
	case n <= 64:
		return 64
	case n <= 128:
		return 128
	}
	return 256
}

func launcherIcon(target string, size ...int) ([]byte, error) {
	sz := 64
	if len(size) > 0 && size[0] > 0 {
		sz = size[0]
	}
	key := strings.ToLower(target)
	ext := strings.ToLower(filepath.Ext(target))
	st, err := os.Stat(target)
	if err == nil && !st.IsDir() {
		switch ext {
		case ".exe", ".lnk", ".ico", ".url", ".appref-ms", ".msc", ".cpl", "":
		default:
			key = "ext:" + ext
		}
	} else if err == nil && st.IsDir() {
		key = "dir"
		if isDriveRoot(target) {
			key = strings.ToLower(target)
		}
	}
	key += "@" + strconv.Itoa(sz)
	iconMu.Lock()
	b, ok := iconCache[key]
	iconMu.Unlock()
	if ok {
		return b, nil
	}
	b, err = plat.IconPNG(target, sz)
	if err != nil {
		return nil, err
	}
	iconMu.Lock()
	if _, had := iconCache[key]; !had {
		iconCache[key] = b
		iconOrder = append(iconOrder, key)
		iconBytes += len(b)
		for iconBytes > iconCacheMax && len(iconOrder) > 1 {
			old := iconOrder[0]
			iconOrder = iconOrder[1:]
			iconBytes -= len(iconCache[old])
			delete(iconCache, old)
		}
	}
	iconMu.Unlock()
	return b, nil
}

// trimIcons (au repos) : les icônes les plus anciennes partent au-delà de cette taille.
func trimIcons(limit int) {
	iconMu.Lock()
	defer iconMu.Unlock()
	for iconBytes > limit && len(iconOrder) > 0 {
		old := iconOrder[0]
		iconOrder = iconOrder[1:]
		iconBytes -= len(iconCache[old])
		delete(iconCache, old)
	}
	iconOrder = append([]string{}, iconOrder...)
}

var iconFails sync.Map

// iconFailOnce note dans le journal une icône introuvable (une fois par élément).
func iconFailOnce(title string, sources []string, err error) {
	if _, seen := iconFails.LoadOrStore(title, true); !seen {
		logf("recherche : pas d'icône pour « %s » (%s) : %v", title, strings.Join(sources, " | "), err)
	}
}

func isDriveRoot(p string) bool {
	return len(p) <= 3 && len(p) >= 2 && p[1] == ':' && unicode.IsLetter(rune(p[0]))
}

// PickItem : un choix pour un champ (valeur à écrire dans le champ).
type PickItem struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Sub     string `json:"sub,omitempty"`
	Value   string `json:"value"`
	Process string `json:"process,omitempty"` // appli : nom du programme
	Icon    bool   `json:"icon,omitempty"`
}

// Pick cherche des applis (app, process), des fichiers (file) ou des
// dossiers (folder) dans l'index de la recherche.
func (l *Launcher) Pick(kind, q string) []PickItem {
	q = strings.TrimSpace(q)
	out := []PickItem{}
	if q == "" {
		return out
	}
	var items []*LItem
	switch kind {
	case "file", "folder":
		items = l.Search("f " + q)
	case "app", "process":
		items = l.Search(q)
	default:
		items = append(l.Search(q), l.Search("f "+q)...)
	}
	seen := map[string]bool{}
	for _, it := range items {
		ok := false
		switch kind {
		case "app", "process":
			ok = it.Kind == "app"
		case "file":
			ok = it.Kind == "file"
		case "folder":
			ok = it.Kind == "folder"
		default:
			ok = it.Kind == "app" || it.Kind == "file" || it.Kind == "folder"
		}
		if !ok || seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		v := it.target
		if kind == "process" {
			exe := it.extra
			if exe == "" {
				exe = it.target
			}
			v = strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
			if v == "" || strings.Contains(it.target, "AppsFolder") && it.extra == "" {
				continue // appli du Store : pas de nom de programme fiable
			}
		}
		pi := PickItem{ID: it.ID, Kind: it.Kind, Title: it.Title, Sub: it.Sub, Value: v, Icon: it.Icon}
		if it.Kind == "app" && it.extra != "" {
			pi.Process = processNameOf(it.extra)
		}
		out = append(out, pi)
		if len(out) >= 30 {
			break
		}
	}
	return out
}

func firstOr(list []string) string {
	if len(list) > 0 {
		return list[0]
	}
	return ""
}
