package main

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Page Automatisations : tout ce qui se lance tout seul, au même endroit,
// avec le dernier lancement de chacun, les rappels en attente et de quoi
// comprendre pourquoi une automatisation ne part pas (appareils vus).

type autoItem struct {
	ShortcutID string     `json:"shortcutId"`
	Name       string     `json:"name"`
	Glyph      string     `json:"glyph"`
	Color      string     `json:"color"`
	Index      int        `json:"index"`
	Trigger    Trigger    `json:"trigger"`
	Last       *RunReport `json:"last,omitempty"`
	// Appareil : les entrées de Windows qui correspondent en ce moment (pour
	// vérifier le nom choisi) ; Watched : l'automatisation est bien surveillée.
	Seen    []string `json:"seen"`
	Watched bool     `json:"watched,omitempty"`
	// Heure prévue manquée (ms) : PC éteint, en veille, ou Declic fermé.
	Missed int64 `json:"missed,omitempty"`
}

func (e *Engine) LastAuto() map[string]RunReport {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]RunReport, len(e.lastAuto))
	for k, v := range e.lastAuto {
		out[k] = v
	}
	return out
}

func (a *App) automationRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/automations", func(w http.ResponseWriter, r *http.Request) {
		last := a.engine.LastAuto()
		lastRun := map[string]int64{}
		for _, h := range a.engine.History() {
			lastRun[h.ShortcutID] = max(lastRun[h.ShortcutID], h.StartedAt)
		}
		items := []autoItem{}
		var devices []string
		devRead := false
		for _, sc := range a.store.List() {
			for i, t := range sc.Triggers {
				it := autoItem{ShortcutID: sc.ID, Name: sc.Name, Glyph: sc.Glyph, Color: sc.Color, Index: i, Trigger: t}
				if (t.Type == "device_on" || t.Type == "device_off") && strings.TrimSpace(t.Match) != "" {
					if !devRead {
						devices, devRead = plat.Devices(), true
					}
					it.Seen = []string{}
					for _, d := range devices {
						if matchAny(t.Match, d) && len(it.Seen) < 12 {
							it.Seen = append(it.Seen, d)
						}
					}
					it.Watched = !t.Disabled && a.auto != nil
				}
				if a.auto != nil {
					it.Missed = a.auto.missed.missedAt(sc, i, lastRun[sc.ID])
				}
				if l, ok := last[sc.ID]; ok {
					l := l
					it.Last = &l
				}
				items = append(items, it)
			}
		}
		runs := []RunReport{}
		for _, h := range a.engine.History() {
			if h.Source == "automatisation" && len(runs) < 15 {
				h.Log = nil
				h.Result = preview(h.Result, 200)
				runs = append(runs, h)
			}
		}
		rem := []Reminder{}
		if reminders != nil {
			rem = reminders.List()
		}
		writeJSON(w, 200, map[string]any{"items": items, "runs": runs, "reminders": rem})
	})
}

// activeAppCached : l'appli au premier plan (« obs64 »), relue au plus deux
// fois par seconde quel que soit le nombre d'appareils qui la demandent.
var activeApp struct {
	mu  sync.Mutex
	at  time.Time
	app string
}

func activeAppCached() string {
	activeApp.mu.Lock()
	defer activeApp.mu.Unlock()
	if time.Since(activeApp.at) > 500*time.Millisecond {
		a, _ := plat.WindowOp("active_app", "")
		a = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a)), ".exe")
		if strings.HasPrefix(a, "declic") {
			a = ""
		}
		activeApp.app, activeApp.at = a, time.Now()
	}
	return activeApp.app
}

// runningLinkedApps : les applis liées (pages en mode « ouverte ») qui tournent.
func runningLinkedApps(pages []LauncherPage) []string {
	out := []string{}
	var names map[string]bool
	for _, p := range pages {
		if p.AppsMode != "open" || p.Apps == "" {
			continue
		}
		if names == nil {
			var err error
			if names, err = plat.ProcessNames(); err != nil {
				return out
			}
		}
		for _, a := range strings.Split(p.Apps, ",") {
			a = strings.TrimSpace(a)
			if a != "" && names[normProc(a)] && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}
