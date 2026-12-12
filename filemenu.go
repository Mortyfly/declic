package main

import (
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Raccourcis dans le menu clic droit de l'Explorateur.

// FileMenu : sur quels fichiers le raccourci apparaît au clic droit.
type FileMenu struct {
	Types string `json:"types"`           // images, text, pdf, docs, video, audio, all, folders, ou « jpg, png »
	Batch bool   `json:"batch,omitempty"` // plusieurs fichiers sélectionnés : un seul lancement avec la liste
}

var menuTypeExts = map[string][]string{
	"images": {"jpg", "jpeg", "png", "gif", "bmp", "webp", "heic", "heif", "tif", "tiff"},
	"text":   {"txt", "md", "csv", "json", "log", "xml", "ini", "yaml", "yml", "html", "htm", "css", "js", "ts", "py", "go", "bat", "ps1"},
	"pdf":    {"pdf"},
	"docs":   {"pdf", "doc", "docx", "odt", "rtf", "xls", "xlsx", "ods", "ppt", "pptx", "odp", "txt", "md", "csv"},
	"video":  {"mp4", "mov", "mkv", "avi", "webm", "m4v", "wmv"},
	"audio":  {"mp3", "wav", "flac", "m4a", "ogg", "aac", "wma"},
}

// MenuEntry : une ligne du menu clic droit, avec ses cibles dans le registre :
// « .jpg » (extension), « * » (tous les fichiers) ou « Directory » (dossiers).
type MenuEntry struct {
	ID, Name string
	Targets  []string
}

func fileMenuTargets(types string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(t string) {
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	for _, part := range strings.FieldsFunc(strings.ToLower(types), func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		part = strings.TrimPrefix(strings.TrimSpace(part), ".")
		switch {
		case part == "all" || part == "*":
			add("*")
		case part == "folders" || part == "dossiers":
			add("Directory")
		case menuTypeExts[part] != nil:
			for _, e := range menuTypeExts[part] {
				add("." + e)
			}
		case isSafeExt(part):
			add("." + part)
		}
	}
	return out
}

func isSafeExt(s string) bool {
	if s == "" || len(s) > 12 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (a *App) menuEntries() []MenuEntry {
	var out []MenuEntry
	for _, sc := range a.store.List() {
		if sc.Menu == nil {
			continue
		}
		if t := fileMenuTargets(sc.Menu.Types); len(t) > 0 {
			out = append(out, MenuEntry{ID: sc.ID, Name: sc.Name, Targets: t})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// menuSync réécrit le registre quand la liste change (avec un petit délai
// pour regrouper les enregistrements successifs de l'éditeur).
type menuSync struct {
	mu    sync.Mutex
	timer *time.Timer
	last  string
}

func (a *App) refreshFileMenu(force bool) {
	a.menu.mu.Lock()
	defer a.menu.mu.Unlock()
	if a.menu.timer != nil {
		a.menu.timer.Stop()
	}
	a.menu.timer = time.AfterFunc(800*time.Millisecond, func() {
		entries := a.menuEntries()
		var sig strings.Builder
		for _, e := range entries {
			sig.WriteString(e.ID + "|" + e.Name + "|" + strings.Join(e.Targets, ",") + "\n")
		}
		a.menu.mu.Lock()
		same := sig.String() == a.menu.last
		a.menu.last = sig.String()
		a.menu.mu.Unlock()
		if same && !force {
			return
		}
		if err := plat.SetFileMenu(entries); err != nil {
			logf("menu clic droit : %v", err)
		} else {
			logf("menu clic droit : %d raccourci(s)", len(entries))
		}
	})
}

// ---------------------------------------------------------------------------
// Lancement depuis le menu : Windows lance Declic.exe une fois par fichier
// sélectionné. On regroupe les fichiers qui arrivent ensemble pour un même
// raccourci, puis on lance une fois (liste) ou une fois par fichier.

type menuBatch struct {
	mu      sync.Mutex
	pending map[string][]string
	timers  map[string]*time.Timer
}

func (a *App) queueMenuRun(id string, paths []string) {
	b := &a.menuRuns
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil {
		b.pending, b.timers = map[string][]string{}, map[string]*time.Timer{}
	}
	b.pending[id] = append(b.pending[id], paths...)
	if t := b.timers[id]; t != nil {
		t.Stop()
	}
	b.timers[id] = time.AfterFunc(700*time.Millisecond, func() {
		b.mu.Lock()
		list := b.pending[id]
		delete(b.pending, id)
		delete(b.timers, id)
		b.mu.Unlock()
		sc, ok := a.store.Find(id)
		if !ok {
			plat.Notify(appName, "Raccourci introuvable : "+id)
			return
		}
		if sc.Menu != nil && sc.Menu.Batch {
			a.engine.Run(sc, strings.Join(list, "\n"), "menu clic droit")
			return
		}
		for _, p := range list {
			a.engine.Run(sc, p, "menu clic droit")
		}
	})
}
