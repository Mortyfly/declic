package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Scènes de bureau : une photo des applis ouvertes (place, taille, écran), du
// son et de l'affichage, remise en place par l'étape « Scène de bureau ».
// Rien n'est fermé : une fenêtre qui n'est pas dans la scène reste, réduite au
// besoin. Les scènes restent sur ce PC (elles ne partent pas avec un partage).

type Scene struct {
	Name    string        `json:"name"`
	At      int64         `json:"at"`
	Windows []WindowState `json:"windows"` // du premier plan au fond
	Volume  int           `json:"volume"`  // -1 : inconnu
	Muted   bool          `json:"muted,omitempty"`
	Output  string        `json:"output,omitempty"` // sortie audio
	Mode    *DisplayMode  `json:"mode,omitempty"`
}

var catalogScenes = []ActionDef{
	{Type: "scene", Name: "Scène de bureau", Category: catSystem, Glyph: "home",
		Description: "Remet les applis, leur place, le son et l'écran comme ils étaient quand la scène a été enregistrée. Les applis fermées sont rouvertes ; les documents, eux, ne le sont pas.",
		Summary:     "{op} : {name}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "restore", Options: opts("restore", "Remettre la scène", "save", "Enregistrer le bureau actuel")},
			{Key: "name", Label: "Nom de la scène", Kind: "scene", Template: true, Placeholder: "Travail"},
			{Key: "open", Label: "Rouvrir les applis fermées", Kind: "bool", Default: "true"},
			{Key: "sound", Label: "Remettre le volume et la sortie audio", Kind: "bool", Default: "true"},
			{Key: "screen", Label: "Remettre la définition de l'écran", Kind: "bool", Default: "false"},
			{Key: "others", Label: "Réduire les autres fenêtres", Kind: "bool", Default: "false"},
		}},
}

type sceneStore struct {
	mu   sync.Mutex
	path string
	list map[string]*Scene // clé : nom sans casse ni accents
}

func sceneKey(name string) string { return strings.ToLower(foldName(strings.TrimSpace(name))) }

func newSceneStore(dir string) *sceneStore {
	s := &sceneStore{path: filepath.Join(dir, "scenes.json"), list: map[string]*Scene{}}
	var l []*Scene
	if loadJSON(s.path, &l) == nil {
		for _, x := range l {
			if x != nil && sceneKey(x.Name) != "" {
				s.list[sceneKey(x.Name)] = x
			}
		}
	}
	return s
}

func (s *sceneStore) all() []*Scene {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Scene, 0, len(s.list))
	for _, x := range s.list {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

func (s *sceneStore) get(name string) *Scene {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list[sceneKey(name)]
}

func (s *sceneStore) set(name string, x *Scene) error {
	s.mu.Lock()
	if x == nil {
		delete(s.list, sceneKey(name))
	} else {
		s.list[sceneKey(name)] = x
	}
	s.mu.Unlock()
	b, err := json.MarshalIndent(s.all(), "", " ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, b)
}

func isOwnWindow(w WindowState) bool {
	self, _ := os.Executable()
	return w.Target != "" && strings.EqualFold(w.Target, self)
}

// captureScene photographie le bureau (les fenêtres de Declic à part).
func captureScene(name string) *Scene {
	sc := &Scene{Name: strings.TrimSpace(name), At: time.Now().UnixMilli(), Volume: -1, Windows: []WindowState{}}
	for _, w := range plat.WindowStates() {
		if !isOwnWindow(w) && w.Target != "" {
			sc.Windows = append(sc.Windows, w)
		}
	}
	if v, m, err := plat.MasterVolume(); err == nil {
		sc.Volume, sc.Muted = v, m
	}
	if l, err := plat.AudioDevices(false); err == nil {
		for _, d := range l {
			if d.Default {
				sc.Output = d.Name
			}
		}
	}
	if _, cur, err := plat.DisplayModes(); err == nil && cur.W > 0 {
		sc.Mode = &cur
	}
	return sc
}

// matchWindows associe chaque fenêtre de la scène à une fenêtre ouverte de la
// même appli : le même titre d'abord, puis la plus ressemblante. nil : fermée.
func matchWindows(want, now []WindowState) []*WindowState {
	out, used := make([]*WindowState, len(want)), map[int]bool{}
	same := func(a, b WindowState) bool {
		return strings.EqualFold(a.Target, b.Target) || (normProc(a.Process) == normProc(b.Process) && !strings.HasPrefix(a.Target, "shell:"))
	}
	for pass := range 3 {
		for i, w := range want {
			if out[i] != nil {
				continue
			}
			for j := range now {
				if used[j] || !same(w, now[j]) {
					continue
				}
				if pass == 0 && w.Title != now[j].Title || pass == 1 && !sharesWord(w.Title, now[j].Title) {
					continue
				}
				used[j], out[i] = true, &now[j]
				break
			}
		}
	}
	return out
}

// sharesWord : un mot en commun, hors nom de l'appli (à la fin du titre).
func sharesWord(a, b string) bool {
	words := func(s string) []string {
		if i := strings.LastIndexAny(s, "-–—"); i > 0 {
			s = s[:i]
		}
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == '.' || r == '\\' || r == '/' })
	}
	wb := words(b)
	for _, w := range words(a) {
		if len(w) > 3 && slices.Contains(wb, w) {
			return true
		}
	}
	return false
}

var squirrelDir = regexp.MustCompile(`(?i)[\\/]app-[\d.]+[^\\/]*[\\/]([^\\/]+\.exe)$`)

// sceneLaunch : quoi lancer. Discord, Slack… changent de dossier à chaque mise
// à jour ; leur lanceur (Update.exe) retrouve la bonne version.
func sceneLaunch(target string) (string, string) {
	if m := squirrelDir.FindStringSubmatchIndex(target); m != nil {
		up := target[:m[0]] + `\Update.exe`
		if _, err := os.Stat(up); err == nil {
			return up, "--processStart " + target[m[2]:m[3]]
		}
	}
	return target, ""
}

var sceneWait = 15 * time.Second // temps laissé aux applis pour s'ouvrir

type sceneOpts struct{ Open, Sound, Screen, Others bool }

// restoreScene remet la scène ; renvoie ce qui n'a pas pu l'être.
func restoreScene(ctx context.Context, sc *Scene, o sceneOpts) (placed int, missing []string, err error) {
	if o.Screen && sc.Mode != nil {
		if _, cur, err := plat.DisplayModes(); err == nil && cur != *sc.Mode {
			if err := plat.SetDisplayMode(sc.Mode.W, sc.Mode.H, sc.Mode.Hz); err != nil {
				missing = append(missing, T("définition de l'écran"))
			}
		}
	}
	if o.Sound {
		if sc.Output != "" {
			if _, err := plat.SetAudioDevice(false, sc.Output); err != nil {
				missing = append(missing, sc.Output)
			}
		}
		if sc.Volume >= 0 {
			_ = plat.SetMasterVolume(sc.Volume)
			_ = plat.SetAudioMuted(false, sc.Muted)
		}
	}
	now := plat.WindowStates()
	found := matchWindows(sc.Windows, now)
	done := make([]bool, len(sc.Windows))
	place := func() {
		for i := len(found) - 1; i >= 0; i-- { // du fond vers le premier plan
			if found[i] == nil || done[i] {
				continue
			}
			done[i] = true
			if plat.SetWindowState(found[i].Handle, sc.Windows[i]) == nil {
				placed++
			} else {
				missing = append(missing, sceneAppName(sc.Windows[i]))
			}
		}
	}
	place()
	if o.Others {
		keep := map[uintptr]bool{}
		for _, f := range found {
			if f != nil {
				keep[f.Handle] = true
			}
		}
		for _, w := range now {
			if !keep[w.Handle] && w.Show != "min" && !isOwnWindow(w) {
				w.Show = "min"
				_ = plat.SetWindowState(w.Handle, w)
			}
		}
	}
	if o.Open {
		launched, waiting := map[string]bool{}, 0
		for i, f := range found {
			if t := strings.ToLower(sc.Windows[i].Target); f == nil && !launched[t] {
				launched[t] = true
				if plat.Open(sceneLaunch(sc.Windows[i].Target)) == nil {
					waiting++
				}
			}
		}
		for end := time.Now().Add(sceneWait); waiting > 0 && time.Now().Before(end); {
			select {
			case <-ctx.Done():
				return placed, missing, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
			next := matchWindows(sc.Windows, plat.WindowStates())
			waiting = 0
			open := map[string]bool{}
			for i := range next {
				if done[i] {
					continue
				}
				if found[i] = next[i]; next[i] != nil {
					open[strings.ToLower(sc.Windows[i].Target)] = true
				}
			}
			for i := range next {
				// Une appli à deux fenêtres n'en rouvre souvent qu'une : on n'attend pas l'autre.
				if t := strings.ToLower(sc.Windows[i].Target); !done[i] && next[i] == nil && launched[t] && !open[t] && !appPlaced(sc, done, t) {
					waiting++
				}
			}
			place()
		}
	}
	for i := range done {
		if n := sceneAppName(sc.Windows[i]); !done[i] && !slices.Contains(missing, n) {
			missing = append(missing, n)
		}
	}
	return placed, missing, nil
}

func appPlaced(sc *Scene, done []bool, target string) bool {
	for i, w := range sc.Windows {
		if done[i] && strings.EqualFold(w.Target, target) {
			return true
		}
	}
	return false
}

func sceneAppName(w WindowState) string {
	n := strings.TrimSuffix(strings.TrimSuffix(w.Process, ".exe"), ".EXE")
	if strings.EqualFold(n, "ApplicationFrameHost") && w.Title != "" {
		return w.Title
	}
	return n
}

func (e *Engine) execScene(a Action, def *ActionDef, rc *runCtx) (string, error) {
	name := strings.TrimSpace(rc.expand(param(a, def, "name")))
	if name == "" {
		return "", errors.New(T("nom de la scène à indiquer"))
	}
	if param(a, def, "op") == "save" {
		sc := captureScene(name)
		return "", e.scenes.set(name, sc)
	}
	sc := e.scenes.get(name)
	if sc == nil {
		return "", fmt.Errorf(T("aucune scène « %s » : l'enregistrer d'abord"), name)
	}
	on := func(k string) bool { return boolParam(a.Params, def, k) }
	_, missing, err := restoreScene(rc.ctx, sc, sceneOpts{on("open"), on("sound"), on("screen"), on("others")})
	if err != nil {
		return "", err
	}
	if len(missing) > 0 {
		rc.addLog("   " + T("pas remis en place :") + " " + strings.Join(missing, ", "))
	}
	return "", nil
}

type sceneInfo struct {
	Name   string   `json:"name"`
	At     int64    `json:"at"`
	Apps   []string `json:"apps"`
	Volume int      `json:"volume"`
	Output string   `json:"output,omitempty"`
}

func (s *Scene) info() sceneInfo {
	i := sceneInfo{Name: s.Name, At: s.At, Volume: s.Volume, Output: s.Output, Apps: []string{}}
	for _, w := range s.Windows {
		if n := sceneAppName(w); !slices.Contains(i.Apps, n) {
			i.Apps = append(i.Apps, n)
		}
	}
	return i
}

// newSceneShortcut enregistre le bureau et crée le raccourci qui le remet.
func (a *App) newSceneShortcut(name string) (*Shortcut, error) {
	if name == "" {
		name = T("Bureau du") + " " + time.Now().Format("02/01 15:04")
	}
	if err := a.engine.scenes.set(name, captureScene(name)); err != nil {
		return nil, err
	}
	sc := &Shortcut{ID: newID(), Name: name, Glyph: "home", Color: "#0f766e",
		Actions: []Action{{Type: "scene", Params: map[string]string{"op": "restore", "name": name}}}}
	return sc, a.store.Put(sc)
}

func (a *App) sceneRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/scenes", func(w http.ResponseWriter, r *http.Request) {
		out := []sceneInfo{}
		for _, s := range a.engine.scenes.all() {
			out = append(out, s.info())
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("POST /api/scenes", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Name string }
		_ = readJSON(r, &body)
		if strings.TrimSpace(body.Name) == "" {
			writeErr(w, 400, T("nom de la scène à indiquer"))
			return
		}
		sc := captureScene(body.Name)
		if err := a.engine.scenes.set(body.Name, sc); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, sc.info())
	})
}
