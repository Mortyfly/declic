package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Automations surveille les déclencheurs (heure, applis, clé USB…) et
// lance les raccourcis correspondants.
type Automations struct {
	app      *App
	mu       sync.Mutex
	procs    map[string]bool
	lastTime map[string]string // clé déclencheur → minute du dernier lancement
	stop     chan struct{}
	sn       *sensors
	// Dernière lecture des batteries des appareils (alerte batterie faible).
	battChecked time.Time
	world       worldSensors // notifications, soleil, manette… (automation_world.go)
	missed      missedTimes  // heures prévues manquées (automation_missed.go)
}

var triggerLabels = map[string]string{
	"startup":     "au démarrage de Declic",
	"time":        "à heure fixe",
	"app_start":   "à l'ouverture d'une appli",
	"app_stop":    "à la fermeture d'une appli",
	"usb":         "au branchement d'une clé USB",
	"iphone_file": "à la réception d'un fichier du téléphone",
}

func NewAutomations(app *App) *Automations {
	return &Automations{app: app, lastTime: map[string]string{}, stop: make(chan struct{}),
		missed: missedTimes{path: filepath.Join(app.store.dir, "automatisations.json"), delay: 20 * time.Second}, world: newWorld(app.store.dir)}
}

func normProc(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n != "" && !strings.HasSuffix(n, ".exe") {
		n += ".exe"
	}
	return n
}

// Fire lance tous les raccourcis dont un déclencheur actif correspond.
func (a *Automations) Fire(kind, detail, input string) int {
	n := 0
	for _, sc := range a.app.store.List() {
		for _, t := range sc.Triggers {
			if t.Disabled || t.Type != kind {
				continue
			}
			if (kind == "app_start" || kind == "app_stop") && !procMatches(t.Process, detail) {
				continue
			}
			logf("automatisation « %s » : %s %s", sc.Name, triggerLabels[kind], detail)
			n++
			go a.app.engine.Run(sc, input, "automatisation")
			break // un seul lancement par raccourci et par événement
		}
	}
	return n
}

// needsProcessWatch indique si au moins un déclencheur surveille les applis.
func (a *Automations) needs(kinds ...string) bool {
	for _, sc := range a.app.store.List() {
		for _, t := range sc.Triggers {
			if t.Disabled || ((t.Type == "app_start" || t.Type == "app_stop") && strings.TrimSpace(t.Process) == "") {
				continue // appli pas encore indiquée : rien à surveiller
			}
			if (t.Type == "device_on" || t.Type == "device_off" || t.Type == "folder_file") && strings.TrimSpace(t.Match+t.Folder) == "" {
				continue
			}
			if (t.Type == "sun" || t.Type == "web_page" || t.Type == "gamepad") && strings.TrimSpace(t.Match) == "" {
				continue
			}
			if t.Type == "app_focus" && strings.TrimSpace(t.Process) == "" {
				continue
			}
			for _, k := range kinds {
				if t.Type == k {
					return true
				}
			}
		}
	}
	return false
}

// checkProcesses compare la liste des processus avec la précédente.
func (a *Automations) checkProcesses() {
	if !a.needs("app_start", "app_stop") {
		a.mu.Lock()
		a.procs = nil
		a.mu.Unlock()
		return
	}
	now, err := plat.ProcessNames()
	if err != nil {
		return
	}
	a.mu.Lock()
	prev := a.procs
	a.procs = now
	a.mu.Unlock()
	if prev == nil {
		return // premier relevé : on ne déclenche rien
	}
	for p := range now {
		if !prev[p] {
			a.Fire("app_start", p, p)
		}
	}
	for p := range prev {
		if !now[p] {
			a.Fire("app_stop", p, p)
		}
	}
}

func isoWeekday(t time.Time) int {
	d := int(t.Weekday())
	if d == 0 {
		return 7
	}
	return d
}

func (a *Automations) checkTime(now time.Time) {
	hm := now.Format("15:04")
	stamp := now.Format("2006-01-02 15:04")
	for _, sc := range a.app.store.List() {
		for i, t := range sc.Triggers {
			if t.Disabled || t.Type != "time" || normalizeHM(t.Time) != hm {
				continue
			}
			if len(t.Days) > 0 {
				ok := false
				for _, d := range t.Days {
					if d == isoWeekday(now) {
						ok = true
					}
				}
				if !ok {
					continue
				}
			}
			key := fmt.Sprintf("%s#%d", sc.ID, i)
			a.mu.Lock()
			done := a.lastTime[key] == stamp
			a.lastTime[key] = stamp
			a.mu.Unlock()
			if !done {
				logf("automatisation « %s » : %s %s", sc.Name, triggerLabels["time"], hm)
				go a.app.engine.Run(sc, "", "automatisation")
			}
		}
	}
}

// normalizeHM accepte « 8:30 », « 08h30 », « 8h » …
func normalizeHM(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "h", ":")))
	var h, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		if _, err := fmt.Sscanf(s, "%d:", &h); err != nil {
			return ""
		}
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}

func (a *Automations) Start() {
	go func() {
		time.Sleep(8 * time.Second) // laisse la session s'installer
		a.Fire("startup", "", "")
	}()
	a.startSensors()
	go func() {
		procTick := time.NewTicker(2 * time.Second)
		timeTick := time.NewTicker(10 * time.Second)
		defer procTick.Stop()
		defer timeTick.Stop()
		for {
			select {
			case <-a.stop:
				return
			case <-procTick.C:
				a.checkProcesses()
			case now := <-timeTick.C:
				a.catchUp(now)
				a.checkTime(now)
			}
		}
	}()
}

// procMatches accepte une liste de programmes séparés par des virgules.
func procMatches(list, name string) bool {
	n := normProc(name)
	for _, p := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' }) {
		if p = normProc(p); p != "" && p == n {
			return true
		}
	}
	return false
}
