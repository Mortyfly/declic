package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Applis épinglées, applis récentes, et fichiers récents d'une appli
// (« word » puis Tab dans la recherche).

// RecentFile : un fichier ouvert récemment. App : le programme quand la
// source le dit (listes d'Office), sinon on le déduit du type de fichier.
type RecentFile struct {
	Path string
	At   time.Time
	App  string // « winword.exe »
}

// RecentApp : une appli ouverte depuis Declic.
type RecentApp struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Exe    string `json:"exe,omitempty"`
	Icon   string `json:"icon,omitempty"`
	Store  bool   `json:"store,omitempty"`
	At     int64  `json:"at"`
}

type recentApps struct {
	mu   sync.Mutex
	list []RecentApp
	path string
}

func (r *recentApps) load(dir string) {
	r.path = filepath.Join(dir, "applis-recentes.json")
	if b, err := os.ReadFile(r.path); err == nil {
		_ = json.Unmarshal(b, &r.list)
	}
}

// appKey : ce qui identifie une appli parmi les récentes. Un raccourci du
// Bureau, l'entrée du menu Démarrer et l'exe d'origine sont la même appli.
func appKey(target, exe string) string {
	if exe != "" && strings.EqualFold(filepath.Ext(exe), ".exe") {
		return strings.ToLower(filepath.Clean(exe))
	}
	return strings.ToLower(target)
}

// isShortcutFile : un raccourci (son nom et son icône sont plus lisibles que
// ceux de l'exe : « Google Chrome » plutôt que « chrome »).
func isShortcutFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".lnk", ".url", ".appref-ms":
		return true
	}
	return strings.HasPrefix(strings.ToLower(p), "shell:")
}

func (r *recentApps) note(a RecentApp) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a.At = learnClock().UnixMilli() // même horloge que le classement (tests)
	key := appKey(a.Target, a.Exe)
	out := []RecentApp{a}
	for _, x := range r.list {
		if appKey(x.Target, x.Exe) == key || strings.EqualFold(x.Target, a.Target) {
			// Même appli : l'exe lancé seul garde le nom et l'icône du raccourci.
			if !isShortcutFile(a.Target) && isShortcutFile(x.Target) {
				out[0].Name, out[0].Target, out[0].Icon, out[0].Store = x.Name, x.Target, x.Icon, x.Store
				if out[0].Exe == "" {
					out[0].Exe = x.Exe
				}
			}
			continue
		}
		if len(out) < 16 {
			out = append(out, x)
		}
	}
	r.list = out
	if r.path != "" {
		b, _ := json.Marshal(out)
		_ = writeFileAtomic(r.path, b)
	}
}

func (r *recentApps) all() []RecentApp {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]RecentApp(nil), r.list...)
}

// cleanAppName : « Elden Ring.url » → « Elden Ring » (raccourcis Steam, sites…).
func cleanAppName(n string) string {
	switch strings.ToLower(filepath.Ext(n)) {
	case ".url", ".lnk", ".appref-ms":
		if t := strings.TrimSpace(strings.TrimSuffix(n, filepath.Ext(n))); t != "" {
			return t
		}
	}
	return n
}

// appItem : un résultat « appli » (pour la recherche, les récents, le téléphone).
func appItem(a AppEntry) *LItem {
	sub := T("Application")
	if a.Store {
		sub = T("Application du Microsoft Store")
	}
	return &LItem{ID: "app:" + strings.ToLower(a.Target), Kind: "app", Title: cleanAppName(a.Name), Sub: sub, Glyph: "bolt", Icon: true,
		target: a.Target, extra: a.Exe, alts: iconSources(a), Actions: appActions(a)}
}

// RecentAppItems : les applis récentes, prêtes à lancer (et leurs icônes).
func (l *Launcher) RecentAppItems(n int) []*LItem {
	out := []*LItem{}
	seen := map[string]bool{}
	for _, a := range l.recents.all() {
		if len(out) >= n {
			break
		}
		if k := appKey(a.Target, a.Exe); seen[k] {
			continue // ancienne liste : deux entrées pour la même appli
		} else {
			seen[k] = true
		}
		it := appItem(AppEntry{Name: a.Name, Target: a.Target, Exe: a.Exe, Icon: a.Icon, Store: a.Store})
		it.Sub = agoFR(a.At / 1000)
		out = append(out, it)
	}
	l.remember(out)
	return out
}

func (l *Launcher) remember(items []*LItem) {
	l.mu.Lock()
	for _, it := range items {
		l.items[it.ID] = it
	}
	l.mu.Unlock()
}

// appExeName : le programme d'une appli (« winword.exe »), "" si inconnu.
func appExeName(it *LItem) string {
	p := it.extra
	if p == "" && strings.EqualFold(filepath.Ext(it.target), ".lnk") {
		p = expandWinEnv(lnkTarget(it.target))
	}
	if p == "" && strings.EqualFold(filepath.Ext(it.target), ".exe") {
		p = it.target
	}
	if !strings.EqualFold(filepath.Ext(p), ".exe") {
		return ""
	}
	return winBase(p)
}

// winBase : le nom de fichier, en minuscules, d'un chemin Windows.
func winBase(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		p = p[i+1:]
	}
	return strings.ToLower(p)
}

// AppFiles : les fichiers récents ouverts avec cette appli, les plus récents d'abord.
func (l *Launcher) AppFiles(id string, n int) ([]*LItem, error) {
	it, ok := l.item(id)
	if !ok || it.Kind != "app" {
		return nil, errors.New(T("résultat expiré : relancer la recherche"))
	}
	exe := appExeName(it)
	if exe == "" {
		return nil, nil
	}
	files := plat.RecentFiles()
	sort.SliceStable(files, func(i, j int) bool { return files[i].At.After(files[j].At) })
	handler := map[string]string{}
	seen := map[string]bool{}
	var out []*LItem
	for _, f := range files {
		key := strings.ToLower(f.Path)
		if f.Path == "" || seen[key] {
			continue
		}
		seen[key] = true
		match := strings.EqualFold(f.App, exe)
		if f.App == "" {
			ext := strings.ToLower(filepath.Ext(f.Path))
			if ext == "" || ext == ".exe" || ext == ".lnk" {
				continue
			}
			h, ok := handler[ext]
			if !ok {
				h = winBase(plat.ExeForExt(ext))
				handler[ext] = h
			}
			match = h == exe
		}
		if !match {
			continue
		}
		st, err := os.Stat(f.Path)
		if err != nil || st.IsDir() {
			continue
		}
		fi := fileItem(f.Path, false, 0)
		fi.Sub = shortPath(filepath.Dir(f.Path))
		if !f.At.IsZero() {
			fi.Sub += " · " + agoFR(f.At.Unix())
		}
		fi.extra = it.target // ouvrir avec cette appli
		out = append(out, fi)
		if len(out) >= n {
			break
		}
	}
	l.remember(out)
	return out, nil
}

// PinApp crée une touche « appli » (avec la vraie icône) pour un résultat.
func (l *Launcher) PinApp(id string) (*Shortcut, bool, error) {
	it, ok := l.item(id)
	if !ok || it.Kind != "app" {
		return nil, false, errors.New(T("résultat expiré : relancer la recherche"))
	}
	return l.app.pinApp(it.Title, it.target, it.alts)
}

func (a *App) pinApp(name, target string, iconSrc []string) (*Shortcut, bool, error) {
	for _, sc := range a.store.List() {
		if sc.PinnedApp != "" && strings.EqualFold(sc.PinnedApp, target) {
			return sc, false, nil
		}
	}
	sc := &Shortcut{ID: newID(), Name: cleanAppName(name), Glyph: "bolt", Color: "#3A3A3C", InTray: false, PinnedApp: target,
		Actions: []Action{{Type: "open", Params: map[string]string{"target": target}}}, Triggers: []Trigger{}}
	if len(iconSrc) == 0 {
		iconSrc = []string{target}
	}
	for _, src := range iconSrc {
		if png, err := plat.IconPNG(src, 256); err == nil && len(png) > 0 {
			if img, err := storeImage(png, "png"); err == nil {
				sc.Image = img
			}
			break
		}
	}
	appStateButton(sc, append([]string{target}, iconSrc...))
	if err := a.store.Put(sc); err != nil {
		return nil, false, err
	}
	logf("appli épinglée : %s", name)
	return sc, true, nil
}

// Couleurs d'une touche d'appli : ouverte (vert) ou fermée (gris).
const (
	appOnColor  = "#34C759"
	appOffColor = "#3A3A3C"
)

// pinnedProcess : le programme à surveiller pour une appli épinglée ("" si
// on ne peut pas le savoir, par exemple une appli du Store).
func pinnedProcess(sources []string) string {
	// Un .exe d'abord (le vrai programme), puis les raccourcis .lnk.
	var exes, others []string
	for _, s := range sources {
		if strings.EqualFold(filepath.Ext(strings.TrimSpace(s)), ".exe") {
			exes = append(exes, s)
		} else {
			others = append(others, s)
		}
	}
	for _, s := range append(exes, others...) {
		low := strings.ToLower(strings.TrimSpace(s))
		if low == "" || strings.HasPrefix(low, "shell:") || strings.Contains(low, "!") || strings.Contains(low, "://") {
			continue
		}
		if p := processNameOf(s); p != "" && !strings.Contains(p, ".") {
			return p
		}
	}
	return ""
}

// appStateButton fait d'une appli épinglée une touche à états : verte quand
// l'appli tourne, grise sinon, toujours avec son icône. Un appui l'ouvre, ou
// la ferme si elle tourne (comme son bouton ×).
func appStateButton(sc *Shortcut, sources []string) bool {
	proc := pinnedProcess(sources)
	if proc == "" || sc.PinnedApp == "" {
		return false
	}
	sc.States = &StateButton{Source: "app", App: &AppRef{Name: sc.Name, Target: sc.PinnedApp, Process: proc},
		States: []BtnState{
			{ID: "on", Name: sc.Name, Glyph: sc.Glyph, Color: appOnColor, Image: sc.Image},
			{ID: "off", Name: sc.Name, Glyph: sc.Glyph, Color: appOffColor, Image: sc.Image},
		}}
	sc.Actions = []Action{{Type: "state_set", Params: map[string]string{"op": "next"}}}
	return true
}

func pinMessage(sc *Shortcut, created bool) string {
	if !created {
		return fmt.Sprintf(T("« %s » est déjà épinglé."), sc.Name)
	}
	return fmt.Sprintf(T("« %s » épinglé : une touche dans Raccourcis (filtre Applis)."), sc.Name)
}

// upgradePinnedApps : les applis épinglées avant la 0.18 deviennent des
// touches à états (ouverte ou fermée), et leurs icônes passent en 256 px.
func (a *App) upgradePinnedApps() {
	for _, sc := range a.store.List() {
		// Touches d'applis nommées « Jeu.url » : le nom seul.
		if sc.PinnedApp != "" && cleanAppName(sc.Name) != sc.Name {
			cp := *sc
			cp.Name = cleanAppName(cp.Name)
			if cp.States != nil {
				st := *cp.States
				st.States = append([]BtnState(nil), st.States...)
				for i := range st.States {
					st.States[i].Name = cleanAppName(st.States[i].Name)
				}
				if st.App != nil {
					app := *st.App
					app.Name = cleanAppName(app.Name)
					st.App = &app
				}
				cp.States = &st
			}
			_ = a.store.Put(&cp)
			if g, ok := a.store.Get(sc.ID); ok {
				sc = g
			}
		}
		// 0.19.0 : un appui sur une appli ouverte la mettait au premier plan ;
		// désormais il la ferme (vrai interrupteur).
		if sc.PinnedApp != "" && sc.States != nil && sc.States.Source == "app" && len(sc.Actions) == 6 &&
			sc.Actions[0].Type == "state_switch" && sc.Actions[4].Type == "window" && sc.Actions[4].Params["op"] == "focus_app" {
			cp := *sc
			cp.Actions = []Action{{Type: "state_set", Params: map[string]string{"op": "next"}}}
			if err := a.store.Put(&cp); err != nil {
				logf("touche d'appli %s : %v", cp.Name, err)
			}
			continue
		}
		if sc.PinnedApp == "" || sc.States != nil || len(sc.Actions) != 1 || sc.Actions[0].Type != "open" ||
			!strings.EqualFold(sc.Actions[0].Params["target"], sc.PinnedApp) {
			continue
		}
		cp := *sc
		if appStateButton(&cp, []string{cp.PinnedApp}) {
			_ = a.store.Put(&cp)
		}
	}
}

// upgradePinnedIcons reprend en 256 px les icônes des applis épinglées
// enregistrées plus petites (floues sur les grandes touches).
func (a *App) upgradePinnedIcons() {
	for _, sc := range a.store.List() {
		if sc.PinnedApp == "" || sc.Image == "" || !strings.HasSuffix(sc.Image, ".png") {
			continue
		}
		f, err := os.Open(filepath.Join(imagesDir(), sc.Image))
		if err != nil {
			continue
		}
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width >= 200 {
			continue
		}
		png, err := plat.IconPNG(sc.PinnedApp, 256)
		if err != nil {
			continue
		}
		if c2, _, err := image.DecodeConfig(bytes.NewReader(png)); err != nil || c2.Width <= cfg.Width {
			continue
		}
		id, err := storeImage(png, "png")
		if err != nil {
			continue
		}
		cp := *sc
		cp.Image = id
		if cp.States != nil {
			st := *cp.States
			st.States = append([]BtnState(nil), st.States...)
			for i := range st.States {
				if st.States[i].Image == sc.Image {
					st.States[i].Image = id
				}
			}
			cp.States = &st
		}
		_ = a.store.Put(&cp)
	}
}
