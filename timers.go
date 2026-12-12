package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Minuteurs et rappels : une notification (et, si besoin, un raccourci) à une
// heure donnée, sans bloquer le raccourci qui les a programmés. Gardés dans
// un fichier : ils survivent au redémarrage de Déclic et du PC.

type Reminder struct {
	ID       string `json:"id"`
	At       int64  `json:"at"` // millisecondes Unix
	Title    string `json:"title"`
	Message  string `json:"message,omitempty"`
	Shortcut string `json:"shortcut,omitempty"` // raccourci à lancer aussi
	From     string `json:"from,omitempty"`     // raccourci qui l'a programmé
}

type Reminders struct {
	mu    sync.Mutex
	list  []Reminder
	path  string
	wake  chan struct{}
	fire  func(Reminder) // remplacé dans les tests
	clock func() time.Time
}

const maxReminders = 200

var reminders *Reminders

func NewReminders(dir string, fire func(Reminder)) *Reminders {
	r := &Reminders{path: filepath.Join(dir, "rappels.json"), wake: make(chan struct{}, 1), fire: fire, clock: time.Now}
	if b, err := os.ReadFile(r.path); err == nil {
		_ = json.Unmarshal(b, &r.list)
	}
	return r
}

func (r *Reminders) save() {
	b, _ := json.MarshalIndent(r.list, "", " ")
	tmp := r.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, r.path)
	}
}

func (r *Reminders) Add(rem Reminder) (Reminder, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.list) >= maxReminders {
		return rem, fmt.Errorf(T("%d rappels sont déjà en attente : en annuler dans la page Automatisations"), maxReminders)
	}
	rem.ID = randomHex(6)
	r.list = append(r.list, rem)
	sort.SliceStable(r.list, func(i, j int) bool { return r.list[i].At < r.list[j].At })
	r.save()
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return rem, nil
}

func (r *Reminders) List() []Reminder {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Reminder{}, r.list...)
}

func (r *Reminders) Cancel(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, x := range r.list {
		if x.ID == id {
			r.list = append(r.list[:i], r.list[i+1:]...)
			r.save()
			return true
		}
	}
	return false
}

// due retire et renvoie les rappels arrivés à échéance.
func (r *Reminders) due() []Reminder {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock().UnixMilli()
	var out []Reminder
	keep := r.list[:0]
	for _, x := range r.list {
		if x.At <= now {
			out = append(out, x)
		} else {
			keep = append(keep, x)
		}
	}
	if len(out) > 0 {
		r.list = keep
		r.save()
	}
	return out
}

func (r *Reminders) next() (time.Duration, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.list) == 0 {
		return 0, false
	}
	return time.Until(time.UnixMilli(r.list[0].At)), true
}

// Start : attend la prochaine échéance (aucune activité s'il n'y a rien).
func (r *Reminders) Start() {
	go func() {
		for {
			for _, x := range r.due() {
				late := r.clock().Sub(time.UnixMilli(x.At))
				if late > 12*time.Hour {
					logf("rappel « %s » : échéance dépassée de plus de 12 h, abandonné", x.Title)
					continue
				}
				if late > 2*time.Minute { // le PC était éteint ou en veille à l'heure dite
					x.Message = strings.TrimSpace(x.Message + " " + fmt.Sprintf(T("(prévu à %s)"), time.UnixMilli(x.At).Format("15:04")))
				}
				logf("rappel « %s »", x.Title)
				r.fire(x)
			}
			d, ok := r.next()
			var timer <-chan time.Time
			if ok {
				// Réveil au plus toutes les 30 s près de l'échéance : une mise en
				// veille du PC décale les minuteries longues.
				timer = time.After(max(200*time.Millisecond, min(d, 30*time.Second)))
			}
			select {
			case <-r.wake:
			case <-timer:
			}
		}
	}()
}

// addTimer : étape « Minuteur ou rappel ».
func (e *Engine) addTimer(when string, amount float64, unit, at, title, message, shortcut string) (string, error) {
	if reminders == nil {
		return "", errors.New(T("minuteurs indisponibles"))
	}
	now := time.Now()
	var t time.Time
	if when == "at" {
		hm := normalizeHM(at)
		if hm == "" {
			return "", fmt.Errorf(T("heure invalide « %s » (ex. 18:30)"), at)
		}
		t, _ = time.ParseInLocation("2006-01-02 15:04", now.Format("2006-01-02 ")+hm, time.Local)
		if !t.After(now) {
			t = t.Add(24 * time.Hour)
		}
	} else {
		mult := map[string]float64{"s": 1, "h": 3600}[unit]
		if mult == 0 {
			mult = 60
		}
		d := time.Duration(amount * mult * float64(time.Second))
		if d < time.Second || d > 30*24*time.Hour {
			return "", errors.New(T("durée du minuteur : entre 1 seconde et 30 jours"))
		}
		t = now.Add(d)
	}
	if strings.TrimSpace(title) == "" {
		title = T("Minuteur terminé")
	}
	if shortcut != "" {
		if _, ok := e.store.Find(shortcut); !ok {
			return "", errors.New(T("raccourci à lancer introuvable"))
		}
	}
	if _, err := reminders.Add(Reminder{At: t.UnixMilli(), Title: preview(title, 120), Message: preview(message, 300), Shortcut: shortcut}); err != nil {
		return "", err
	}
	if t.YearDay() != now.YearDay() {
		return t.Format("02/01 15:04"), nil
	}
	return t.Format("15:04"), nil
}

// fireReminder : la notification, puis le raccourci éventuel.
func (a *App) fireReminder(r Reminder) {
	plat.Notify(r.Title, r.Message)
	if r.Shortcut == "" {
		return
	}
	if sc, ok := a.store.Find(r.Shortcut); ok {
		go a.engine.Run(sc, r.Message, "automatisation")
	}
}

func (a *App) reminderRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/reminders", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, reminders.List())
	})
	api.HandleFunc("DELETE /api/reminders/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !reminders.Cancel(r.PathValue("id")) {
			writeErr(w, 404, T("rappel introuvable"))
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
