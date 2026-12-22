package main

import (
	"context"
	"net/http"
	"sort"
	"time"
)

// ---------------------------------------------------------------------------
// Raccourcis en cours : chaque lancement peut être arrêté (touche appuyée une
// seconde fois, menu près de l'horloge, recherche, étape « Arrêter un
// raccourci en cours »). L'arrêt vaut pour les attentes, les boucles, les
// questions affichées et les commandes lancées, avec leurs programmes enfants.

type activeRun struct {
	info   RunInfo
	cancel context.CancelFunc
}

// RunInfo : un raccourci en cours, tel que l'interface le montre.
type RunInfo struct {
	ID         int64  `json:"id"`
	ShortcutID string `json:"shortcutId"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	StartedAt  int64  `json:"startedAt"`
}

// begin note un lancement ; done est à appeler à la fin.
func (e *Engine) begin(sc *Shortcut, source string) (ctx context.Context, id int64, done func()) {
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runSeq++
	id = e.runSeq
	if e.active == nil {
		e.active = map[int64]*activeRun{}
	}
	e.active[id] = &activeRun{cancel: cancel, info: RunInfo{ID: id, ShortcutID: sc.ID, Name: sc.Name, Source: source, StartedAt: time.Now().UnixMilli()}}
	return ctx, id, func() {
		cancel()
		e.mu.Lock()
		delete(e.active, id)
		e.mu.Unlock()
	}
}

// Running : les raccourcis en cours, le plus ancien d'abord.
func (e *Engine) Running() []RunInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RunInfo, 0, len(e.active))
	for _, r := range e.active {
		out = append(out, r.info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// StopRuns arrête les lancements en cours d'un raccourci (tous si shortcutID est
// vide), sauf le lancement except (0 = aucun). Renvoie combien ont été arrêtés.
func (e *Engine) StopRuns(shortcutID string, except int64) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for id, r := range e.active {
		if id == except || (shortcutID != "" && r.info.ShortcutID != shortcutID) {
			continue
		}
		r.cancel()
		logf("arrêt demandé : « %s »", r.info.Name)
		n++
	}
	return n
}

func (a *App) runRoutes(api *http.ServeMux) {
	a.dryRoutes(api)
	a.undoRoutes(api)
	a.worldRoutes(api)
	a.sceneRoutes(api)
	a.gestureRoutes(api)
	a.basketRoutes(api)
	a.gameRoutes(api)
	a.clicRoutes(api)
	api.HandleFunc("GET /api/runs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.engine.Running())
	})
	api.HandleFunc("POST /api/shortcuts/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]int{"stopped": a.engine.StopRuns(r.PathValue("id"), 0)})
	})
}
