package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
)

// Lancements comptés, sur ce PC seulement : la mascotte fête le 100ᵉ, le 500ᵉ,
// le 1000ᵉ… une fois chacun, à la prochaine ouverture de l'appli ou de la
// télécommande. Aucun détail n'est gardé, juste le nombre.

type milestones struct {
	mu   sync.Mutex
	path string
	N    int `json:"n"`
	Seen int `json:"seen"` // dernier cap fêté
}

func newMilestones(dir string) *milestones {
	m := &milestones{path: filepath.Join(dir, "compteur.json")}
	_ = loadJSON(m.path, m)
	return m
}

// milestoneAt : le dernier cap atteint avec n lancements (0 : aucun).
func milestoneAt(n int) int {
	if n >= 10000 {
		return n / 10000 * 10000
	}
	for _, c := range []int{5000, 2000, 1000, 500, 100} {
		if n >= c {
			return c
		}
	}
	return 0
}

func (m *milestones) save() {
	if b, err := json.Marshal(m); err == nil {
		_ = writeFileAtomic(m.path, b)
	}
}

func (m *milestones) add() {
	if m == nil { // moteur sans dossier de données (tests)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.N++
	// Au plus une écriture tous les dix lancements : une automatisation à la
	// minute ne doit pas faire travailler le disque pour un simple compteur.
	if m.N%10 == 0 {
		m.save()
	}
}

func (m *milestones) pending() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := milestoneAt(m.N); c > m.Seen {
		return c
	}
	return 0
}

func (m *milestones) done(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n = milestoneAt(min(n, m.N)); n > m.Seen {
		m.Seen = n
		m.save()
	}
}

func (a *App) clicRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/clic", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]int{"running": len(a.engine.Running()), "celebrate": a.engine.miles.pending()})
	})
	api.HandleFunc("POST /api/clic/seen", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			N int `json:"n"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		a.engine.miles.done(body.N)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
