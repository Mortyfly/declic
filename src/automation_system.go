package main

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Déclencheurs « système » : réveil du PC, appli au premier plan,
// intervalle régulier, Internet revenu ou perdu, changement de morceau,
// batterie chargée. Comme les autres, ils ne coûtent rien tant qu'aucune
// automatisation active ne les utilise.

func init() {
	for k, v := range map[string]string{
		"wake":         "au réveil du PC",
		"app_focus":    "quand une appli passe au premier plan",
		"interval":     "à intervalle régulier",
		"online":       "quand Internet revient",
		"offline":      "quand Internet est perdu",
		"media_change": "quand le morceau change",
		"battery_full": "quand la batterie est chargée",
	} {
		triggerLabels[k] = v
	}
}

// systemSensors : mémoire de ces déclencheurs.
type systemSensors struct {
	lastTick  time.Time
	focus     string
	focusInit bool
	interval  map[string]time.Time
	net       int // 0 inconnu, 1 en ligne, 2 hors ligne
	netSeen   int // dernier relevé (confirmé au relevé suivant)
	netBusy   atomic.Bool
	media     string
	mediaInit bool
	battFull  map[string]bool
}

func (a *Automations) sensorsSys() *systemSensors {
	s := a.sense()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sys == nil {
		s.sys = &systemSensors{interval: map[string]time.Time{}, battFull: map[string]bool{}}
	}
	return s.sys
}

// checkWake : un trou de plus de 45 s entre deux relevés (qui ont lieu
// toutes les 3 s) : le PC dormait.
func (a *Automations) checkWake(now time.Time) {
	now = now.Round(0) // heure de l'horloge : le compteur interne s'arrête pendant la veille
	v := a.sensorsSys()
	s := a.sense()
	s.mu.Lock()
	last := v.lastTick
	v.lastTick = now
	s.mu.Unlock()
	if last.IsZero() {
		return
	}
	if gap := now.Sub(last); gap > 45*time.Second {
		logf("réveil du PC détecté (%s sans relevé)", gap.Round(time.Second))
		if a.needs("wake") {
			mins := strconv.Itoa(int(gap.Minutes()))
			a.fireEach("wake", func(Trigger, int, *Shortcut) (string, bool) { return mins, true })
		}
	}
}

// checkFocus : l'appli au premier plan a changé.
func (a *Automations) checkFocus() {
	v := a.sensorsSys()
	s := a.sense()
	if !a.needs("app_focus") {
		s.mu.Lock()
		v.focusInit = false
		s.mu.Unlock()
		return
	}
	cur, _ := plat.WindowOp("active_app", "")
	cur = strings.ToLower(cur)
	s.mu.Lock()
	prev, first := v.focus, !v.focusInit
	v.focus, v.focusInit = cur, true
	s.mu.Unlock()
	if first || cur == "" || cur == prev {
		return
	}
	a.fireEach("app_focus", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
		return cur, strings.TrimSpace(t.Process) != "" && procMatches(t.Process, cur)
	})
}

// checkInterval : toutes les N minutes, à compter du démarrage (ou de l'activation).
func (a *Automations) checkInterval(now time.Time) {
	if !a.needs("interval") {
		return
	}
	v := a.sensorsSys()
	s := a.sense()
	seen := map[string]bool{}
	a.fireEach("interval", func(t Trigger, i int, sc *Shortcut) (string, bool) {
		mins := t.Level
		if mins <= 0 {
			mins = 30
		}
		key := sc.ID + "#" + strconv.Itoa(i) + "#" + strconv.Itoa(mins)
		seen[key] = true
		s.mu.Lock()
		defer s.mu.Unlock()
		last, ok := v.interval[key]
		if !ok {
			v.interval[key] = now
			return "", false
		}
		if now.Sub(last) >= time.Duration(mins)*time.Minute-5*time.Second {
			v.interval[key] = now
			return strconv.Itoa(mins), true
		}
		return "", false
	})
	s.mu.Lock()
	for k := range v.interval {
		if !seen[k] {
			delete(v.interval, k)
		}
	}
	s.mu.Unlock()
}

// checkOnline : Internet perdu ou revenu, confirmé sur deux relevés.
func (a *Automations) checkOnline() {
	v := a.sensorsSys()
	s := a.sense()
	if !a.needs("online", "offline") {
		s.mu.Lock()
		v.net, v.netSeen = 0, 0
		s.mu.Unlock()
		return
	}
	if !v.netBusy.CompareAndSwap(false, true) {
		return // le relevé précédent n'a pas fini
	}
	defer v.netBusy.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	state := 2
	if online(ctx, "") {
		state = 1
	}
	cancel()
	s.mu.Lock()
	confirmed := v.netSeen == state
	v.netSeen = state
	prev := v.net
	if confirmed {
		v.net = state
	}
	s.mu.Unlock()
	if !confirmed || prev == 0 || prev == state {
		return
	}
	kind := "offline"
	if state == 1 {
		kind = "online"
	}
	a.fireEach(kind, func(Trigger, int, *Shortcut) (string, bool) { return "", true })
}

// checkMedia : un nouveau morceau (ou une nouvelle vidéo) est en lecture.
func (a *Automations) checkMedia() {
	v := a.sensorsSys()
	s := a.sense()
	if !a.needs("media_change") {
		s.mu.Lock()
		v.mediaInit = false
		s.mu.Unlock()
		return
	}
	m, err := plat.MediaNow()
	if err != nil || !m.Playing || m.Title == "" {
		return
	}
	cur := m.Title
	if m.Artist != "" {
		cur = m.Artist + " – " + m.Title
	}
	s.mu.Lock()
	prev, first := v.media, !v.mediaInit
	v.media, v.mediaInit = cur, true
	s.mu.Unlock()
	if first || prev == cur {
		return
	}
	a.fireEach("media_change", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
		return cur, matchAny(t.Match, cur+" "+prettyAppID(m.App))
	})
}

// checkBatteryFull : sur secteur, la batterie atteint le niveau choisi (une
// fois par charge).
func (a *Automations) checkBatteryFull() {
	if !a.needs("battery_full") {
		return
	}
	st := plat.Sense()
	v := a.sensorsSys()
	s := a.sense()
	a.fireEach("battery_full", func(t Trigger, i int, sc *Shortcut) (string, bool) {
		lvl := t.Level
		if lvl <= 0 || lvl > 100 {
			lvl = 100
		}
		key := sc.ID + "#" + strconv.Itoa(i)
		s.mu.Lock()
		defer s.mu.Unlock()
		if st.AC != 1 || st.Battery < 0 || st.Battery < lvl-3 {
			delete(v.battFull, key) // débranché ou redescendu : prêt pour la prochaine charge
			return "", false
		}
		if st.Battery >= lvl && !v.battFull[key] {
			v.battFull[key] = true
			return strconv.Itoa(st.Battery), true
		}
		return "", false
	})
}
