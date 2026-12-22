package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Batteries des appareils sans fil (souris, claviers, casques, manettes) :
// lues directement, sans logiciel du fabricant. Lecture seule : Declic ne
// change aucun réglage des appareils.

type batteryDevice struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`   // mouse, keyboard, headset, gamepad, other
	Source    string    `json:"source"` // logitech, bluetooth
	Level     int       `json:"level"`  // 0 à 100, -1 si inconnu
	Charging  bool      `json:"charging"`
	Full      bool      `json:"full,omitempty"`
	Approx    bool      `json:"approx,omitempty"`
	Connected bool      `json:"connected"`
	Updated   time.Time `json:"updated"`
	Seen      time.Time `json:"seen,omitempty"` // dernière fois vu connecté
}

// batteryKind devine le type d'appareil d'après son nom, quand l'appareil ne
// le dit pas lui-même.
func batteryKind(name string) string {
	n := strings.ToLower(name)
	switch {
	case containsAny(n, "controller", "manette", "gamepad", "dualsense", "dualshock", "joy-con", "8bitdo"):
		return "gamepad"
	case containsAny(n, "mouse", "souris", "mx master", "mx anywhere", "superlight", "g502", "g305", "g703", "g903", "viper", "deathadder", "basilisk"):
		return "mouse"
	case containsAny(n, "keyboard", "clavier", "keys", "mx mechanical", "k380", "k780", "craft"):
		return "keyboard"
	case containsAny(n, "headset", "headphone", "casque", "buds", "airpods", "wh-", "wf-", "earbuds", "arctis", "cloud", "jabra", "bose", "beats"):
		return "headset"
	}
	return "other"
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// cleanBTName retire les suffixes de profil que Windows ajoute aux noms
// Bluetooth (« WH-1000XM4 Hands-Free AG » → « WH-1000XM4 »).
func cleanBTName(n string) string {
	for _, suf := range []string{" Hands-Free AG", " Hands-Free", " Avrcp Transport", " Stereo", " A2DP SNK"} {
		n = strings.TrimSuffix(n, suf)
	}
	return strings.TrimSpace(n)
}

// batteryStore garde la dernière valeur connue de chaque appareil : un appareil
// endormi ou éteint reste affiché avec son dernier niveau, grisé.
type batteryStore struct {
	mu      sync.Mutex
	devices map[string]batteryDevice
	alerted map[string]bool // alerte « batterie faible » déjà donnée
	pending []batteryDevice // passés sous le seuil, pas encore signalés
}

func newBatteryStore() *batteryStore {
	return &batteryStore{devices: map[string]batteryDevice{}, alerted: map[string]bool{}}
}

// merge intègre une lecture complète : les appareils lus sont mis à jour, les
// autres passent « non connectés » en gardant leur dernier niveau. Renvoie les
// appareils qui viennent de passer sous le seuil.
func (s *batteryStore) merge(read []batteryDevice, now time.Time, low int) (lowNow []batteryDevice) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	for _, d := range read {
		seen[d.ID] = true
		old, had := s.devices[d.ID]
		if d.Level < 0 && had { // pas de valeur cette fois : garder l'ancienne
			d.Level, d.Approx = old.Level, old.Approx
		}
		d.Seen = old.Seen
		if d.Connected {
			d.Seen = now
		}
		d.Updated = now
		s.devices[d.ID] = d
		switch {
		case d.Charging || d.Level > low+10:
			delete(s.alerted, d.ID) // réarmé : chargé ou en charge
		case d.Connected && d.Level >= 0 && d.Level <= low && !s.alerted[d.ID]:
			s.alerted[d.ID] = true
			lowNow = append(lowNow, d)
			s.pending = append(s.pending, d)
		}
	}
	for id, d := range s.devices {
		if !seen[id] && d.Connected {
			d.Connected, d.Charging = false, false
			s.devices[id] = d
		}
	}
	return lowNow
}

// load et save : les derniers niveaux connus survivent à un redémarrage (une
// souris en veille ne répond pas, mais reste affichée avec son dernier niveau).
func (s *batteryStore) load(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var list []batteryDevice
	if json.Unmarshal(b, &list) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range list {
		if d.ID != "" && d.Level >= 0 && d.Level <= 100 {
			d.Connected, d.Charging = false, false
			s.devices[d.ID] = d
		}
	}
}

func (s *batteryStore) save(path string) {
	b, err := json.Marshal(s.list())
	if err == nil {
		_ = writeFileAtomic(path, b)
	}
}

// takeLow renvoie (et oublie) les appareils passés sous le seuil.
func (s *batteryStore) takeLow() []batteryDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pending
	s.pending = nil
	return out
}

func (s *batteryStore) list() []batteryDevice {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]batteryDevice, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Connected != out[j].Connected {
			return out[i].Connected
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// visible : la liste à afficher. Deux appareils associés du même nom (un
// casque associé deux fois, ou remplacé) ne s'affichent qu'une fois : ceux
// connectés, sinon le dernier vu connecté.
func (s *batteryStore) visible() []batteryDevice {
	all := s.list()
	byName := map[string][]int{}
	for i, d := range all {
		k := strings.ToLower(d.Kind + "|" + d.Name)
		byName[k] = append(byName[k], i)
	}
	keep := make([]bool, len(all))
	for _, idx := range byName {
		best, anyOn := idx[0], false
		for _, i := range idx {
			if all[i].Connected {
				keep[i], anyOn = true, true
			}
			if all[i].Seen.After(all[best].Seen) {
				best = i
			}
		}
		if !anyOn {
			keep[best] = true
		}
	}
	out := all[:0:0]
	for i, d := range all {
		if keep[i] {
			out = append(out, d)
		}
	}
	return out
}

// ---------------------------------------------------------------- lecture

const batteryLow = 15 // seuil de l'alerte, en %

var (
	batteries   = newBatteryStore()
	batteryMu   sync.Mutex
	batteryLast time.Time
	batteryRun  chan struct{} // lecture en cours (fermé à la fin)
	batteryWait = 1500 * time.Millisecond
	batteryRead = readBatteries
)

// batteriesNow lit le matériel si la dernière lecture date de plus de maxAge.
// Une seule lecture à la fois, à part : un appareil qui ne répond pas ne fait
// jamais attendre une page, qui reçoit alors les derniers niveaux connus.
func batteriesNow(maxAge time.Duration) []batteryDevice {
	batteryMu.Lock()
	path := filepath.Join(dataDir(), "batteries.json")
	if batteryLast.IsZero() {
		batteries.load(path)
	}
	run := batteryRun
	if run == nil && (batteryLast.IsZero() || time.Since(batteryLast) >= maxAge) {
		run = make(chan struct{})
		batteryRun, batteryLast = run, time.Now()
		read := batteryRead
		safeGo("batteries", func() {
			defer func() {
				batteryMu.Lock()
				batteryRun = nil
				batteryMu.Unlock()
				close(run)
			}()
			batteries.merge(read(), time.Now(), batteryLow)
			batteries.save(path)
		})
	}
	batteryMu.Unlock()
	if run != nil {
		select {
		case <-run:
		case <-time.After(batteryWait):
		}
	}
	return batteries.visible()
}

func batteryRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/batteries", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"devices": batteriesNow(time.Minute), "low": batteryLow})
	})
	api.HandleFunc("POST /api/batteries/refresh", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"devices": batteriesNow(0), "low": batteryLow})
	})
}

// checkDeviceBatteries : toutes les deux minutes, si l'alerte est activée
// (widget Batteries), prévient quand un appareil passe sous le seuil.
func (a *Automations) checkDeviceBatteries(now time.Time) {
	c := a.app.store.Config()
	if !c.BatteryAlert || !c.ModuleOn("widgets") {
		batteries.takeLow() // rien à signaler : ne pas garder d'alerte en retard
		return
	}
	if now.Sub(a.battChecked) >= 2*time.Minute {
		a.battChecked = now
		go batteriesNow(90 * time.Second) // à part : un appareil lent ne retarde pas les autres déclencheurs
	}
	for _, d := range batteries.takeLow() {
		plat.Notify(T("Batterie faible"), fmt.Sprintf(T("%s : %d %% — à recharger"), d.Name, d.Level))
	}
}
