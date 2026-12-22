package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Automatisations à heure fixe manquées : PC éteint, en veille, ou Declic
// fermé à l'heure prévue. Elles sont signalées dans la page Automatisations, et
// celles qui le demandent (« Rattraper ») se lancent au retour, une seule fois
// même si plusieurs jours ont été sautés.

const missedPersist = 10 * time.Minute

type missedTimes struct {
	mu     sync.Mutex
	path   string
	loaded bool
	saved  time.Time // dernière écriture
	delay  time.Duration
	st     missedState
}

type missedState struct {
	Seen   int64            `json:"seen"`             // dernier relevé de l'heure (ms)
	Missed map[string]int64 `json:"missed,omitempty"` // déclencheur → heure prévue (ms)
}

// missedKey : le déclencheur et son heure ; le régler autrement efface l'oubli.
func missedKey(sc *Shortcut, i int) string {
	return fmt.Sprintf("%s#%d@%s", sc.ID, i, normalizeHM(sc.Triggers[i].Time))
}

// lastDue : la dernière heure prévue d'un déclencheur, sur les 7 derniers jours.
func lastDue(t Trigger, now time.Time) (time.Time, bool) {
	var h, m int
	if _, err := fmt.Sscanf(normalizeHM(t.Time), "%d:%d", &h, &m); err != nil {
		return time.Time{}, false
	}
	for back := range 8 {
		at := time.Date(now.Year(), now.Month(), now.Day()-back, h, m, 0, 0, now.Location())
		if !at.After(now) && (len(t.Days) == 0 || slices.Contains(t.Days, isoWeekday(at))) {
			return at, true
		}
	}
	return time.Time{}, false
}

func (m *missedTimes) loadLocked() {
	if m.loaded {
		return
	}
	m.loaded = true
	if m.path != "" {
		_ = loadJSON(m.path, &m.st)
	}
	if m.st.Missed == nil {
		m.st.Missed = map[string]int64{}
	}
}

// check compare l'heure au relevé précédent. Renvoie les raccourcis à rattraper.
func (m *missedTimes) check(list []*Shortcut, now time.Time) []*Shortcut {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
	seen := time.UnixMilli(m.st.Seen)
	first := m.st.Seen == 0
	m.st.Seen = now.UnixMilli()
	minute := now.Truncate(time.Minute)
	var run []*Shortcut
	keys := map[string]bool{}
	timed, dirty := false, false
	for _, sc := range list {
		again := false
		for i, t := range sc.Triggers {
			if t.Disabled || t.Type != "time" {
				continue
			}
			timed = true
			key := missedKey(sc, i)
			keys[key] = true
			at, ok := lastDue(t, now)
			// L'heure en cours est l'affaire de checkTime ; un déclencheur réglé
			// après l'heure prévue ne l'a pas manquée.
			if !ok || first || !at.After(seen) || at.UnixMilli() <= sc.UpdatedAt {
				continue
			}
			dirty = true
			if !at.Before(minute) {
				delete(m.st.Missed, key)
				continue
			}
			logf("automatisation « %s » manquée à %s (rattrapage : %v)", sc.Name, at.Format("02/01 15:04"), t.CatchUp)
			if t.CatchUp {
				delete(m.st.Missed, key)
				again = true
			} else {
				m.st.Missed[key] = at.UnixMilli()
			}
		}
		if again {
			run = append(run, sc)
		}
	}
	for k := range m.st.Missed {
		if !keys[k] {
			delete(m.st.Missed, k)
			dirty = true
		}
	}
	// Écrit à chaque heure prévue, sinon de temps en temps (rien à garder sans
	// automatisation à heure fixe).
	if timed && (dirty || first || now.Sub(m.saved).Abs() > missedPersist) {
		m.saved = now
		m.saveLocked()
	}
	return run
}

func (m *missedTimes) saveLocked() {
	if m.path == "" {
		return
	}
	b, _ := json.Marshal(m.st)
	if err := writeFileAtomic(m.path, b); err != nil {
		logf("automatisations manquées : %v", err)
	}
}

// missedAt : l'heure prévue manquée d'un déclencheur, 0 si aucune, ou si le
// raccourci a été lancé depuis (lastRun, ms).
func (m *missedTimes) missedAt(sc *Shortcut, i int, lastRun int64) int64 {
	if sc.Triggers[i].Type != "time" || sc.Triggers[i].Disabled {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
	key := missedKey(sc, i)
	at := m.st.Missed[key]
	if at > 0 && lastRun > at {
		delete(m.st.Missed, key)
		m.saveLocked()
		return 0
	}
	return at
}

// catchUp lance les automatisations manquées, l'une après l'autre, une fois le
// réseau et la session revenus.
func (a *Automations) catchUp(now time.Time) {
	list := a.missed.check(a.app.store.List(), now)
	if len(list) == 0 {
		return
	}
	go func() {
		time.Sleep(a.missed.delay)
		for _, sc := range list {
			// Modifié, supprimé ou mis en pause pendant l'attente ?
			cur, ok := a.app.store.Get(sc.ID)
			if !ok || !slices.ContainsFunc(cur.Triggers, func(t Trigger) bool { return t.Type == "time" && t.CatchUp && !t.Disabled }) {
				continue
			}
			logf("automatisation « %s » : rattrapage", cur.Name)
			a.app.engine.Run(cur, "", "automatisation")
		}
	}()
}
