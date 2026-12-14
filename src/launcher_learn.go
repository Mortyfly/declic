package main

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
)

// Classement intelligent de la recherche : chaque lancement est retenu avec
// son contexte (l'appli où l'on travaillait, le moment de la journée). Les
// résultats et les suggestions de la recherche vide montent selon :
//   - la fréquence, qui s'efface avec le temps (ce qui servait il y a trois
//     mois compte moins que ce qui sert cette semaine) ;
//   - l'appli active : ce qui est lancé depuis Photoshop remonte dans Photoshop ;
//   - l'heure : ce qui est lancé le matin remonte le matin.
// Tout reste sur le PC (lanceur.json) ; rien n'est envoyé ailleurs. Le calcul
// se fait à la volée sur quelques centaines d'entrées : pas de surcoût mémoire.

type launcherUse struct {
	N     int            `json:"n"`
	At    int64          `json:"at"`
	Apps  map[string]int `json:"apps,omitempty"` // appli active au lancement → nombre de fois
	Hours []int          `json:"h,omitempty"`    // six tranches de 4 heures
}

// launchCtx : le contexte de la recherche ouverte.
type launchCtx struct {
	app string // programme où l'on travaillait (« photoshop.exe »)
	at  time.Time
}

const (
	useAppsMax  = 8
	hourBuckets = 6
)

var learnClock = time.Now // remplacé dans les tests

func hourBucket(t time.Time) int { return t.Hour() / (24 / hourBuckets) }

// noteContext : appelé à l'ouverture de la recherche. L'appli active est lue
// en sautant les fenêtres de Declic (la recherche est déjà devant).
func (l *Launcher) noteContext() {
	app, _ := plat.WindowOp("active_app", "")
	app = strings.ToLower(strings.TrimSpace(app))
	if strings.HasPrefix(app, "declic") { // aucune autre fenêtre
		app = ""
	}
	l.mu.Lock()
	l.ctx = launchCtx{app: app, at: learnClock()}
	l.mu.Unlock()
}

// current : le contexte s'il est récent (la recherche a été ouverte il y a
// moins de 10 minutes), sinon seulement l'heure.
func (l *Launcher) current() launchCtx {
	now := learnClock()
	c := l.ctx
	if c.at.IsZero() || now.Sub(c.at) > 10*time.Minute {
		return launchCtx{at: now}
	}
	c.at = now
	return c
}

func (l *Launcher) noteUse(id string) {
	l.mu.Lock()
	c := l.current()
	u := l.use[id]
	u.N++
	u.At = c.at.Unix()
	if c.app != "" {
		if u.Apps == nil {
			u.Apps = map[string]int{}
		}
		u.Apps[c.app]++
		if len(u.Apps) > useAppsMax { // on oublie l'appli la moins associée
			minK, minV := "", math.MaxInt
			for k, v := range u.Apps {
				if k != c.app && (v < minV || v == minV && k < minK) {
					minK, minV = k, v
				}
			}
			delete(u.Apps, minK)
		}
	}
	if len(u.Hours) != hourBuckets {
		u.Hours = make([]int, hourBuckets)
	}
	u.Hours[hourBucket(c.at)]++
	// Les compteurs restent bornés : une vieille habitude finit par céder.
	if u.N > 200 {
		u.N = 100
		for k, v := range u.Apps {
			if u.Apps[k] = v / 2; u.Apps[k] == 0 {
				delete(u.Apps, k)
			}
		}
		for i := range u.Hours {
			u.Hours[i] /= 2
		}
	}
	l.use[id] = u
	if len(l.use) > 2000 { // on oublie les plus anciens
		type kv struct {
			k  string
			at int64
		}
		var all []kv
		for k, v := range l.use {
			all = append(all, kv{k, v.At})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
		for _, x := range all[:len(all)-1500] {
			delete(l.use, x.k)
		}
	}
	b, _ := json.Marshal(l.use)
	path := l.usePath
	l.mu.Unlock()
	if path != "" {
		_ = writeFileAtomic(path, b)
	}
}

// useScore : ce que l'habitude ajoute à la pertinence du texte (0 à ~55).
// Le texte tapé reste décisif : un résultat qui correspond mal ne passe pas
// devant un résultat exact juste parce qu'il sert souvent.
func useScore(u launcherUse, c launchCtx) float64 {
	if u.N <= 0 {
		return 0
	}
	age := c.at.Sub(time.Unix(u.At, 0))
	// Fréquence, atténuée par l'ancienneté du dernier lancement (demi-vie ~ 3 semaines).
	decay := math.Pow(0.5, math.Max(0, age.Hours())/(21*24))
	s := math.Min(float64(u.N), 25) * 2.5 * (0.35 + 0.65*decay)
	switch {
	case age < 6*time.Hour:
		s += 10
	case age < 3*24*time.Hour:
		s += 8
	}
	// Appli active : la part des lancements faits depuis cette appli.
	if c.app != "" && len(u.Apps) > 0 {
		if n := u.Apps[c.app]; n > 0 {
			s += math.Min(float64(n), 10)*1.6 + 10*float64(n)/float64(u.N)
		}
	}
	// Moment de la journée (à partir de 3 lancements, sinon c'est du hasard).
	if len(u.Hours) == hourBuckets && u.N >= 3 {
		share := float64(u.Hours[hourBucket(c.at)]) / float64(u.N)
		s += 8 * share
	}
	return s
}

// useBoost : pour un résultat de recherche.
func (l *Launcher) useBoost(id string) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	u, ok := l.use[id]
	if !ok {
		return 0
	}
	return useScore(u, l.current())
}

// Suggestions : la rangée du haut de la recherche vide. Les applis et
// raccourcis lancés le plus récemment, le plus récent à gauche : un ordre
// qu'on peut prévoir. (Le classement intelligent, selon l'appli active et
// l'heure, sert aux résultats tapés.)
func (l *Launcher) Suggestions(n int) []*LItem {
	type cand struct {
		id string
		at int64 // secondes
	}
	last := map[string]int64{}
	l.mu.Lock()
	for id, u := range l.use {
		if strings.HasPrefix(id, "app:") || strings.HasPrefix(id, "sc:") {
			last[id] = u.At
		}
	}
	apps := l.apps
	l.mu.Unlock()
	for _, a := range l.recents.all() {
		id := "app:" + strings.ToLower(a.Target)
		if at := a.At / 1000; at > last[id] {
			last[id] = at
		}
	}
	cands := make([]cand, 0, len(last))
	for id, at := range last {
		cands = append(cands, cand{id, at})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].at != cands[j].at {
			return cands[i].at > cands[j].at
		}
		return cands[i].id < cands[j].id
	})
	byTarget := map[string]AppEntry{}
	for _, a := range apps {
		byTarget["app:"+strings.ToLower(a.Target)] = a
	}
	for _, a := range l.recents.all() { // une appli ouverte par son chemin, hors menu Démarrer
		id := "app:" + strings.ToLower(a.Target)
		if _, ok := byTarget[id]; !ok {
			byTarget[id] = AppEntry{Name: a.Name, Target: a.Target, Exe: a.Exe, Icon: a.Icon, Store: a.Store}
		}
	}
	out := []*LItem{}
	seen := map[string]bool{}
	add := func(it *LItem) {
		if it == nil || seen[it.ID] || len(out) >= n {
			return
		}
		if it.Kind == "app" { // raccourci et exe d'origine : une seule fois
			k := "exe:" + appKey(it.target, it.extra)
			if seen[k] {
				return
			}
			seen[k] = true
		}
		seen[it.ID] = true
		out = append(out, it)
	}
	for _, cd := range cands {
		if strings.HasPrefix(cd.id, "sc:") {
			if sc, ok := l.app.store.Get(strings.TrimPrefix(cd.id, "sc:")); ok {
				add(&LItem{ID: cd.id, Kind: "shortcut", Title: sc.Name, Sub: T("Raccourci Declic"), Glyph: sc.Glyph, Color: sc.Color, target: sc.ID,
					Actions: []LAction{{ID: "open", Label: T("Lancer"), Glyph: "play", Keys: "Entrée"}, {ID: "edit", Label: T("Modifier dans Declic"), Glyph: "edit"}}})
			}
			continue
		}
		if a, ok := byTarget[cd.id]; ok {
			add(appItem(a))
		}
	}
	l.remember(out)
	return out
}
