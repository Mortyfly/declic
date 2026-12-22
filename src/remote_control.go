package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Depuis le téléphone : la souris et le clavier du PC (pavé tactile, à
// autoriser dans la page Téléphone), et le tableau de bord de jeu.

// PointerEvent : un petit geste du pavé tactile. Les déplacements sont
// relatifs, comme ceux d'une souris.
type PointerEvent struct {
	DX     int    `json:"dx"`
	DY     int    `json:"dy"`
	Wheel  int    `json:"wheel"`  // crans × 120, positif vers le haut
	HWheel int    `json:"hwheel"` // positif vers la droite
	Op     string `json:"op"`     // click, right, middle, double, down, up
	Key    string `json:"key"`    // touche parmi padKeys
	Text   string `json:"text"`   // texte à taper
}

var padKeys = []string{"enter", "backspace", "esc", "tab", "space", "up", "down", "left", "right", "delete", "home", "end", "pageup", "pagedown",
	"win", "alt+tab", "alt+f4", "ctrl+c", "ctrl+v", "ctrl+x", "ctrl+z", "ctrl+a", "ctrl+y", "f5", "f11", "alt+left"}

var padOps = []string{"", "click", "right", "middle", "double", "down", "up"}

// padHeld : bouton tenu par le téléphone, relâché si le téléphone se tait
// (réseau perdu, écran verrouillé) pour ne pas laisser un glisser en cours.
var padHeld struct {
	mu sync.Mutex
	t  *time.Timer
}

const padRelease = 4 * time.Second

func pointer(ev PointerEvent) error {
	if !slices.Contains(padOps, ev.Op) || (ev.Key != "" && !slices.Contains(padKeys, ev.Key)) || len(ev.Text) > 4000 {
		return errors.New(T("commande inconnue"))
	}
	lim := func(v, m int) int { return max(-m, min(m, v)) }
	ev.DX, ev.DY, ev.Wheel, ev.HWheel = lim(ev.DX, 4000), lim(ev.DY, 4000), lim(ev.Wheel, 2400), lim(ev.HWheel, 2400)
	padHeld.mu.Lock()
	switch {
	case ev.Op == "down":
		if padHeld.t != nil {
			padHeld.t.Stop()
		}
		padHeld.t = time.AfterFunc(padRelease, func() {
			padHeld.mu.Lock()
			padHeld.t = nil
			padHeld.mu.Unlock()
			_ = plat.Pointer(PointerEvent{Op: "up"})
		})
	case ev.Op == "up" && padHeld.t != nil:
		padHeld.t.Stop()
		padHeld.t = nil
	case padHeld.t != nil:
		padHeld.t.Reset(padRelease)
	}
	padHeld.mu.Unlock()
	if ev.DX != 0 || ev.DY != 0 || ev.Wheel != 0 || ev.HWheel != 0 || ev.Op != "" {
		if err := plat.Pointer(ev); err != nil {
			return err
		}
	}
	if ev.Key != "" {
		return plat.SendKeys(ev.Key)
	}
	if ev.Text != "" {
		return plat.TypeText(ev.Text, 0)
	}
	return nil
}

func (b *Bridge) padRoutes(api *http.ServeMux) {
	api.HandleFunc("POST /api/pointer", func(w http.ResponseWriter, r *http.Request) {
		if !b.app.store.Config().PhonePad {
			writeErr(w, 403, T("le pavé tactile n'est pas autorisé sur le PC (page Téléphone)"))
			return
		}
		var ev PointerEvent
		if err := readJSON(r, &ev); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		if err := pointer(ev); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// ---------------------------------------------------------------------------
// Tableau de bord de jeu

// FullscreenInfo : l'appli en plein écran au premier plan.
type FullscreenInfo struct {
	Process string
	Title   string
	Since   int64 // heure de lancement (ms), 0 si inconnue
}

type GameInfo struct {
	Name    string   `json:"name,omitempty"` // "" : aucun jeu
	Process string   `json:"process,omitempty"`
	Since   int64    `json:"since,omitempty"`
	Front   bool     `json:"front"` // au premier plan en ce moment
	Perf    PerfInfo `json:"perf"`
	MicOff  bool     `json:"micOff"`
	Rec     bool     `json:"rec"`
	Level   int      `json:"level"` // volume du jeu (-1 : pas de son)
	Voice   string   `json:"voice,omitempty"`
	VoiceLv int      `json:"voiceLevel"`
}

var notGames = []string{"chrome.exe", "msedge.exe", "firefox.exe", "brave.exe", "opera.exe", "vivaldi.exe", "vlc.exe", "mpv.exe", "powerpnt.exe", "explorer.exe", "code.exe", "netflix.exe", "applicationframehost.exe", "claude.exe", "spotify.exe"}

var voiceApps = []string{"discord", "teamspeak", "ts3client", "mumble", "teams", "zoom", "skype"}

// gameSeen : le jeu reste affiché quand on passe sur une autre fenêtre, tant
// qu'il tourne.
var gameSeen struct {
	mu   sync.Mutex
	last FullscreenInfo
}

func gameNow() GameInfo {
	out := GameInfo{Level: -1, VoiceLv: -1, Perf: plat.Perf(), Rec: recorder.active()}
	f := plat.FullscreenApp()
	gameSeen.mu.Lock()
	if f.Process != "" && !slices.Contains(notGames, normProc(f.Process)) {
		gameSeen.last, out.Front = f, true
	}
	g := gameSeen.last
	gameSeen.mu.Unlock()
	if g.Process != "" && !out.Front {
		open := slices.ContainsFunc(plat.Windows(), func(w WindowInfo) bool { return normProc(w.Process) == normProc(g.Process) })
		if !open {
			gameSeen.mu.Lock()
			gameSeen.last = FullscreenInfo{}
			gameSeen.mu.Unlock()
			g = FullscreenInfo{}
		}
	}
	if g.Process != "" {
		out.Process, out.Since, out.Name = g.Process, g.Since, strings.TrimSpace(g.Title)
		if out.Name == "" {
			out.Name = strings.TrimSuffix(g.Process, ".exe")
		}
	}
	out.MicOff, _ = plat.AudioMuted(true)
	list, _ := plat.AudioSessions()
	for _, s := range list {
		n := strings.ToLower(s.Name)
		if g.Process != "" && normProc(s.Name) == normProc(g.Process) {
			out.Level = s.Level
		}
		if out.Voice == "" && slices.ContainsFunc(voiceApps, func(v string) bool { return strings.HasPrefix(n, v) }) {
			out.Voice, out.VoiceLv = s.Name, s.Level
		}
	}
	return out
}

func (a *App) gameRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/game", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, gameNow())
	})
	api.HandleFunc("POST /api/game/{op}", func(w http.ResponseWriter, r *http.Request) {
		var err error
		msg := ""
		switch r.PathValue("op") {
		case "mic":
			var off bool
			if off, err = plat.AudioMuted(true); err == nil {
				err = plat.SetAudioMuted(true, !off)
			}
			buttons.forget("mic")
		case "record":
			if recorder.active() {
				msg, err = recorder.stop()
			} else {
				err = recorder.start("mp4", "full", recordDir(""))
			}
		case "shot":
			def, _ := defFor("screenshot")
			rc := &runCtx{ctx: context.Background(), vars: map[string]string{}, source: "téléphone"}
			msg, err = a.engine.exec(Action{Type: "screenshot"}, def, rc)
		default:
			err = errors.New(T("commande inconnue"))
		}
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"file": msg})
	})
}
