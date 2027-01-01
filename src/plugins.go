package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Connexions (plugins) : des applis pilotées par Declic (OBS…).
//
// Une connexion se décrit par un manifeste : ce qu'elle apporte (actions =
// étapes de raccourci, états = variables, événements = automatisations) et
// ses réglages. Le même format servira aux plugins de la communauté
// (plugin.json, voir docs/PLUGINS.md) ; les connexions intégrées le déclarent en Go.

type PluginManifest struct {
	ID          string         `json:"id"` // minuscules, chiffres et tirets : « obs »
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Author      string         `json:"author,omitempty"`
	Description string         `json:"description"`
	Glyph       string         `json:"glyph,omitempty"`
	Color       string         `json:"color,omitempty"`
	Help        string         `json:"help,omitempty"` // comment préparer l'appli
	Link        string         `json:"link,omitempty"`
	Settings    []Field        `json:"settings"` // Kind « password » : secret chiffré
	Actions     []PluginAction `json:"actions"`
	States      []PluginState  `json:"states"`
	Events      []PluginEvent  `json:"events"`
	Widgets     []PluginWidget `json:"widgets,omitempty"`
	// Mini-lanceur : un mot-clé (« ia ») suivi d'un texte appelle une action.
	Launcher []PluginLauncher `json:"launcher,omitempty"`
	// Connexion « web » (sans code) : l'adresse de l'appli et les listes de choix.
	HTTP    *HTTPSpec           `json:"http,omitempty"`
	Options map[string]HTTPList `json:"options,omitempty"`
	// Rempli par Declic : connexion installée depuis un fichier (et non intégrée).
	Installed bool `json:"installed,omitempty"`
}

// PluginLauncher : une extension du mini-lanceur. « ia question » puis
// Entrée appelle Action avec la question dans Param ; Mode « answer »
// affiche la réponse (à copier ou coller), « list » une liste de résultats.
type PluginLauncher struct {
	ID      string        `json:"id"`
	Keyword string        `json:"keyword"`
	Name    string        `json:"name"`
	Hint    string        `json:"hint,omitempty"`
	Glyph   string        `json:"glyph,omitempty"`
	Action  string        `json:"action"`
	Param   string        `json:"param"`
	Mode    string        `json:"mode,omitempty"` // answer (par défaut) ou list
	List    *LauncherList `json:"list,omitempty"`
}

// LauncherList : dans chaque élément du résultat (une liste JSON), où lire
// le titre, le sous-titre, l'adresse à ouvrir ou le texte à copier.
type LauncherList struct {
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	URL   string `json:"url,omitempty"`
	Text  string `json:"text,omitempty"`
}

// PluginWidget : un widget décrit par la connexion, dessiné par Declic
// (aucun code d'affichage dans le plugin).
type PluginWidget struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`            // value (une valeur), stats (plusieurs), toggle (oui / non), buttons
	State string `json:"state,omitempty"` // value, toggle : l'état affiché
	Unit  string `json:"unit,omitempty"`
	Glyph string `json:"glyph,omitempty"`
	PluginLevel
	// stats : les mesures affichées ensemble.
	Values []PluginValue `json:"values,omitempty"`
	// buttons : chaque bouton appelle une action de la connexion.
	Buttons []PluginButton `json:"buttons,omitempty"`
}

type PluginButton struct {
	Label  string            `json:"label"`
	Action string            `json:"action"`
	Params map[string]string `json:"params,omitempty"`
	// Bouton allumé quand l'état State vaut Is (vide : « oui »).
	State string `json:"state,omitempty"`
	Is    string `json:"is,omitempty"`
	Alert bool   `json:"alert,omitempty"` // allumé en rouge (micro coupé…)
	Pin   bool   `json:"pin,omitempty"`   // toujours visible sous une longue liste (Stop)
}

type PluginAction struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Glyph       string       `json:"glyph,omitempty"`
	Summary     string       `json:"summary,omitempty"`
	Produces    bool         `json:"produces,omitempty"`
	Fields      []Field      `json:"fields"`
	Request     *HTTPRequest `json:"request,omitempty"` // connexion « web »
}

type PluginState struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // bool (oui / non) ou text
	// Bouton à états (bool) : apparence et action pour passer à oui / non.
	OnName  string      `json:"onName,omitempty"`
	OffName string      `json:"offName,omitempty"`
	OnColor string      `json:"onColor,omitempty"`
	Glyph   string      `json:"glyph,omitempty"`
	SetOn   *PluginCall `json:"setOn,omitempty"`
	SetOff  *PluginCall `json:"setOff,omitempty"`
	Poll    *HTTPPoll   `json:"poll,omitempty"` // connexion « web » : lu toutes les quelques secondes
}

// PluginCall : une action de la connexion avec ses réglages.
type PluginCall struct {
	Action string            `json:"action"`
	Params map[string]string `json:"params,omitempty"`
}

func contextTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

type PluginEvent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"` // ce qu'il y a dans {{entrée}}
	Match       string `json:"match,omitempty"`       // filtre facultatif (« Nom de la scène »)
}

// pluginImpl : le code d'une connexion.
type pluginImpl interface {
	Manifest() *PluginManifest
	// Start (re)démarre avec ces réglages ; la connexion vit en arrière-plan
	// et rend compte par host. Stop l'arrête.
	Start(settings map[string]string, host *pluginHost)
	Stop()
	Do(ctx context.Context, action string, params map[string]string) (string, error)
	// Options : choix proposés dans un champ (scènes, sources…).
	Options(ctx context.Context, source string) ([]string, error)
}

var builtinPlugins []pluginImpl

func registerBuiltin(p pluginImpl) pluginImpl {
	builtinPlugins = append(builtinPlugins, p)
	return p
}

// pluginCatalog : les actions des connexions, comme étapes de raccourci.
func pluginCatalog() []ActionDef { return pluginDefs(builtinPlugins) }

func pluginDefs(impls []pluginImpl) []ActionDef {
	var out []ActionDef
	for _, p := range impls {
		m := p.Manifest()
		for _, a := range m.Actions {
			fs := a.Fields
			if fs == nil {
				fs = []Field{}
			}
			out = append(out, ActionDef{Type: m.ID + "." + a.ID, Name: a.Name, Category: m.Name, Glyph: firstNonEmpty(a.Glyph, m.Glyph),
				Description: a.Description, Fields: fs, Produces: a.Produces, Summary: a.Summary, Plugin: m.ID})
		}
		for _, e := range m.Events {
			triggerLabels[m.ID+"."+e.ID] = m.Name + " : " + e.Name
		}
	}
	return out
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Registre : réglages enregistrés, état de chaque connexion.

type pluginConf struct {
	Enabled  bool              `json:"enabled"`
	Settings map[string]string `json:"settings,omitempty"`
	Secrets  map[string]string `json:"secrets,omitempty"` // chiffrés (DPAPI), en base64
}

type pluginEntry struct {
	log     []string // dernières lignes (mode développeur)
	impl    pluginImpl
	status  string // off, connecting, ok, error
	message string
	since   int64
	states  map[string]string
	lost    map[string]bool // états que la dernière relecture n'a pas pu lire
	running bool
}

type Plugins struct {
	mu      sync.Mutex
	applyMu sync.Mutex // un démarrage ou arrêt à la fois
	path    string
	conf    map[string]*pluginConf
	entries map[string]*pluginEntry
	order   []string
	fire    func(event, detail, input string)
}

var plugins *Plugins

func NewPlugins(dir string, impls []pluginImpl) *Plugins {
	ps := &Plugins{path: filepath.Join(dir, "connexions.json"), conf: map[string]*pluginConf{}, entries: map[string]*pluginEntry{}}
	if loadJSON(ps.path, &ps.conf) != nil || ps.conf == nil {
		ps.conf = map[string]*pluginConf{}
	}
	for _, p := range impls {
		id := p.Manifest().ID
		if ps.entries[id] != nil {
			continue
		}
		ps.entries[id] = &pluginEntry{impl: p, status: "off", states: map[string]string{}}
		ps.order = append(ps.order, id)
	}
	ps.rebuildDefsLocked()
	return ps
}

// StartAll démarre les connexions activées.
func (ps *Plugins) StartAll() {
	for _, id := range ps.order {
		ps.apply(id)
	}
}

func (ps *Plugins) StopAll() {
	ps.applyMu.Lock()
	defer ps.applyMu.Unlock()
	ps.mu.Lock()
	var stop []pluginImpl
	for _, e := range ps.entries {
		if e.running {
			stop = append(stop, e.impl)
			e.running = false
		}
	}
	ps.mu.Unlock()
	for _, p := range stop {
		p.Stop()
	}
}

// apply (re)démarre ou arrête une connexion selon ses réglages.
func (ps *Plugins) apply(id string) {
	ps.applyMu.Lock()
	defer ps.applyMu.Unlock()
	ps.mu.Lock()
	e := ps.entries[id]
	if e == nil {
		ps.mu.Unlock()
		return
	}
	c := ps.conf[id]
	wasRunning := e.running
	e.running = c != nil && c.Enabled
	settings := ps.settingsLocked(id)
	if !e.running {
		e.status, e.message, e.states = "off", "", map[string]string{}
	} else {
		e.status, e.message = "connecting", ""
	}
	ps.mu.Unlock()
	if wasRunning {
		e.impl.Stop()
	}
	if e.running {
		e.impl.Start(settings, &pluginHost{id: id, ps: ps})
	}
}

// settingsLocked : réglages en clair (secrets déchiffrés), défauts compris.
func (ps *Plugins) settingsLocked(id string) map[string]string {
	out := map[string]string{}
	e := ps.entries[id]
	for _, f := range e.impl.Manifest().Settings {
		out[f.Key] = f.Default
	}
	c := ps.conf[id]
	if c == nil {
		return out
	}
	for k, v := range c.Settings {
		out[k] = v
	}
	for k, v := range c.Secrets {
		b, err := base64.StdEncoding.DecodeString(v)
		if err == nil {
			b, err = plat.Unprotect(b)
		}
		if err != nil {
			logf("connexion %s : secret « %s » illisible (%v)", id, k, err)
			continue
		}
		out[k] = string(b)
	}
	return out
}

func (ps *Plugins) saveLocked() error {
	b, err := json.MarshalIndent(ps.conf, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(ps.path, b)
}

// Configure enregistre activation et réglages. Un secret vide ne change pas
// (il n'est jamais renvoyé à l'interface) ; clear l'efface.
func (ps *Plugins) Configure(id string, enabled *bool, settings map[string]string, clear []string) error {
	ps.mu.Lock()
	e := ps.entries[id]
	if e == nil {
		ps.mu.Unlock()
		return errors.New(T("connexion inconnue"))
	}
	c := ps.conf[id]
	if c == nil {
		c = &pluginConf{}
		ps.conf[id] = c
	}
	if enabled != nil {
		c.Enabled = *enabled
	}
	kinds := map[string]string{}
	for _, f := range e.impl.Manifest().Settings {
		kinds[f.Key] = f.Kind
	}
	for k, v := range settings {
		kind, ok := kinds[k]
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if kind == "password" {
			if v == "" {
				continue
			}
			b, err := plat.Protect([]byte(v))
			if err != nil {
				ps.mu.Unlock()
				return fmt.Errorf(T("mot de passe non enregistré : %v"), err)
			}
			if c.Secrets == nil {
				c.Secrets = map[string]string{}
			}
			c.Secrets[k] = base64.StdEncoding.EncodeToString(b)
			continue
		}
		if c.Settings == nil {
			c.Settings = map[string]string{}
		}
		c.Settings[k] = v
	}
	for _, k := range clear {
		delete(c.Secrets, k)
	}
	err := ps.saveLocked()
	ps.mu.Unlock()
	ps.apply(id)
	return err
}

// Reset oublie toutes les connexions (« Repartir de zéro »).
func (ps *Plugins) Reset() {
	if ps == nil {
		return
	}
	ps.StopAll()
	ps.mu.Lock()
	ps.conf = map[string]*pluginConf{}
	for _, e := range ps.entries {
		e.status, e.message, e.states = "off", "", map[string]string{}
	}
	_ = os.Remove(ps.path)
	ps.mu.Unlock()
}

// pluginView : ce que l'interface reçoit (jamais les secrets).
type pluginView struct {
	*PluginManifest
	Enabled    bool              `json:"enabled"`
	Status     string            `json:"status"`
	Message    string            `json:"message,omitempty"`
	Values     map[string]string `json:"values"`     // réglages non secrets
	SecretsSet map[string]bool   `json:"secretsSet"` // secrets déjà enregistrés
	StateVals  map[string]string `json:"stateValues"`
}

func (ps *Plugins) Views() []pluginView {
	if ps == nil {
		return []pluginView{}
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := []pluginView{}
	for _, id := range ps.order {
		e := ps.entries[id]
		m := e.impl.Manifest()
		v := pluginView{PluginManifest: m, Status: e.status, Message: e.message, Values: map[string]string{}, SecretsSet: map[string]bool{}, StateVals: map[string]string{}}
		for _, f := range m.Settings {
			if f.Kind != "password" {
				v.Values[f.Key] = f.Default
			}
		}
		if c := ps.conf[id]; c != nil {
			v.Enabled = c.Enabled
			for k, val := range c.Settings {
				v.Values[k] = val
			}
			for k := range c.Secrets {
				v.SecretsSet[k] = true
			}
		}
		for k, val := range e.states {
			v.StateVals[k] = val
		}
		out = append(out, v)
	}
	return out
}

// State : valeur d'un état (« obs.scene »), pour {{obs.scene}}.
func (ps *Plugins) State(name string) (string, bool) {
	if ps == nil {
		return "", false
	}
	id, st, ok := strings.Cut(name, ".")
	if !ok {
		return "", false
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.entries[id]
	if e == nil || !e.running {
		return "", false
	}
	for _, s := range e.impl.Manifest().States {
		if s.ID == st {
			v, ok := e.states[st]
			if !ok && s.Kind == "bool" {
				v = T("non")
			}
			return v, true
		}
	}
	return "", false
}

// Fresh : la valeur d'un état lu à la dernière relecture. false s'il n'a
// jamais été lu, si l'appli ne répond plus ou si la connexion est coupée :
// State garde alors l'ancienne valeur, un curseur ne doit pas s'y fier.
func (ps *Plugins) Fresh(name string) (string, bool) {
	if ps == nil {
		return "", false
	}
	id, st, _ := strings.Cut(name, ".")
	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.entries[id]
	if e == nil || !e.running || e.lost[st] {
		return "", false
	}
	v, ok := e.states[st]
	return v, ok
}

// trouble : le message d'une connexion activée dont l'appli ne répond pas.
func (ps *Plugins) trouble(id string) string {
	if ps == nil {
		return ""
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if e := ps.entries[id]; e != nil && e.running && (e.status == "waiting" || e.status == "error") {
		return e.message
	}
	return ""
}

// Do exécute une action d'une connexion.
func (ps *Plugins) Do(ctx context.Context, id, action string, params map[string]string) (string, error) {
	if ps == nil {
		return "", errors.New(T("connexions indisponibles"))
	}
	ps.mu.Lock()
	e := ps.entries[id]
	running := e != nil && e.running
	ps.mu.Unlock()
	if e == nil {
		return "", errors.New(T("connexion inconnue"))
	}
	if !running {
		return "", fmt.Errorf(T("%s n'est pas activé : page Connexions de Declic"), e.impl.Manifest().Name)
	}
	return e.impl.Do(ctx, action, params)
}

// ---------------------------------------------------------------------------
// pluginHost : ce qu'une connexion peut faire dans Declic.

type pluginHost struct {
	id string
	ps *Plugins
}

func (h *pluginHost) entry() *pluginEntry { return h.ps.entries[h.id] }

// Status : off, connecting, ok, error (+ message lisible).
func (h *pluginHost) Status(status, message string) {
	h.ps.mu.Lock()
	defer h.ps.mu.Unlock()
	e := h.entry()
	if e == nil || !e.running {
		return
	}
	if e.status != status || e.message != message {
		e.since = time.Now().UnixMilli()
		line := time.Now().Format("15:04:05") + "  " + T("état") + " : " + status
		if message != "" {
			line += " — " + message
		}
		e.log = append(e.log, line)
		if len(e.log) > 100 {
			e.log = e.log[len(e.log)-100:]
		}
	}
	e.status, e.message = status, message
}

func (h *pluginHost) SetState(id, value string) {
	h.ps.mu.Lock()
	defer h.ps.mu.Unlock()
	if e := h.entry(); e != nil && e.running {
		e.states[id] = value
		delete(e.lost, id)
	}
}

// Lose : un état n'a pas pu être relu ; sa dernière valeur reste connue.
func (h *pluginHost) Lose(id string) {
	h.ps.mu.Lock()
	defer h.ps.mu.Unlock()
	if e := h.entry(); e != nil {
		if e.lost == nil {
			e.lost = map[string]bool{}
		}
		e.lost[id] = true
	}
}

func (h *pluginHost) SetBool(id string, v bool) {
	if v {
		h.SetState(id, T("oui"))
	} else {
		h.SetState(id, T("non"))
	}
}

// Fire déclenche les automatisations « id.event ».
func (h *pluginHost) Fire(event, detail, input string) {
	h.ps.mu.Lock()
	e := h.entry()
	running := e != nil && e.running
	fire := h.ps.fire
	h.ps.mu.Unlock()
	if running && fire != nil {
		fire(h.id+"."+event, detail, input)
	}
}

func (h *pluginHost) Logf(format string, a ...any) {
	logf(h.id+" : "+format, a...)
	h.ps.note(h.id, fmt.Sprintf(format, a...))
}

// note garde une ligne dans le journal de la connexion (mode développeur).
func (ps *Plugins) note(id, line string) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if e := ps.entries[id]; e != nil {
		e.log = append(e.log, time.Now().Format("15:04:05")+"  "+line)
		if len(e.log) > 100 {
			e.log = e.log[len(e.log)-100:]
		}
	}
}

func (ps *Plugins) Log(id string) []string {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if e := ps.entries[id]; e != nil {
		return append([]string{}, e.log...)
	}
	return []string{}
}

// ---------------------------------------------------------------------------
// Automatisations : « quand OBS… ».

func (a *Automations) FirePlugin(kind, detail, input string) int {
	return a.fireEach(kind, func(t Trigger, _ int, _ *Shortcut) (string, bool) {
		return input, matchAny(t.Match, detail)
	})
}

// ---------------------------------------------------------------------------
// Étape de raccourci d'une connexion.

func (e *Engine) execPlugin(a Action, def *ActionDef, rc *runCtx) (string, error) {
	params := map[string]string{}
	for _, f := range def.Fields {
		v := param(a, def, f.Key)
		if f.Template {
			v = rc.expand(v)
		}
		params[f.Key] = v
	}
	_, action, _ := strings.Cut(def.Type, ".")
	ctx, cancel := context.WithTimeout(rc.ctx, 60*time.Second)
	defer cancel()
	return plugins.Do(ctx, def.Plugin, action, params)
}

// ---------------------------------------------------------------------------
// API de l'éditeur.

func (a *App) pluginRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/plugins", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, plugins.Views())
	})
	api.HandleFunc("PUT /api/plugins/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled  *bool             `json:"enabled"`
			Settings map[string]string `json:"settings"`
			Clear    []string          `json:"clear"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		if err := plugins.Configure(r.PathValue("id"), body.Enabled, body.Settings, body.Clear); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, plugins.Views())
	})
	// Connexions installées depuis un fichier .declicplugin.
	api.HandleFunc("POST /api/plugins/preview", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Data string }
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("fichier illisible"))
			return
		}
		m, err := checkPluginFile([]byte(body.Data))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		plugins.mu.Lock()
		_, exists := plugins.entries[m.ID]
		plugins.mu.Unlock()
		writeJSON(w, 200, map[string]any{"manifest": m, "replaces": exists})
	})
	api.HandleFunc("POST /api/plugins/install", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Data string }
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("fichier illisible"))
			return
		}
		m, err := installPlugin([]byte(body.Data))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"manifest": m, "plugins": plugins.Views()})
	})
	api.HandleFunc("DELETE /api/plugins/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := uninstallPlugin(r.PathValue("id")); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, plugins.Views())
	})
	api.HandleFunc("GET /api/plugins/{id}/log", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, plugins.Log(r.PathValue("id")))
	})
	// Exemple et documentation pour créer une connexion.
	api.HandleFunc("POST /api/plugins/example", func(w http.ResponseWriter, r *http.Request) {
		dir := filepath.Join(plat.KnownFolder("downloads"), T("Declic - créer une connexion"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		files := devDocFiles(currentLang())
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f), []byte(readWeb("dev/"+f)), 0o644); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
		plat.Reveal(filepath.Join(dir, files[1]))
		writeJSON(w, 200, map[string]string{"path": dir})
	})
	// Mode développeur : essayer une action et voir sa réponse brute.
	api.HandleFunc("POST /api/plugins/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Action string            `json:"action"`
			Params map[string]string `json:"params"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		id := r.PathValue("id")
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		start := time.Now()
		res, err := plugins.Do(ctx, id, body.Action, body.Params)
		out := map[string]any{"ms": time.Since(start).Milliseconds(), "result": res}
		if err != nil {
			out["error"] = err.Error()
			plugins.note(id, "test "+body.Action+" : "+err.Error())
		} else {
			plugins.note(id, "test "+body.Action+" : ok")
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("GET /api/plugins/{id}/options/{source}", func(w http.ResponseWriter, r *http.Request) {
		// Actions intégrées (sorties audio, modes d'affichage) : mêmes listes de choix.
		if list, ok := coreOptions(r.PathValue("source")); ok {
			writeJSON(w, 200, list)
			return
		}
		plugins.mu.Lock()
		e := plugins.entries[r.PathValue("id")]
		running := e != nil && e.running
		plugins.mu.Unlock()
		if !running {
			writeJSON(w, 200, []string{})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		list, err := e.impl.Options(ctx, r.PathValue("source"))
		if err != nil {
			writeJSON(w, 200, []string{})
			return
		}
		writeJSON(w, 200, list)
	})
}

// reportJSON : réglages des connexions pour un rapport, sans les secrets.
func (ps *Plugins) reportJSON() []byte {
	if ps == nil {
		return nil
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := map[string]any{}
	for id, c := range ps.conf {
		secrets := []string{}
		for k := range c.Secrets {
			secrets = append(secrets, k)
		}
		m := map[string]any{"enabled": c.Enabled, "settings": c.Settings, "secretsSet": secrets}
		if e := ps.entries[id]; e != nil {
			m["status"], m["message"] = e.status, e.message
		}
		out[id] = m
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return b
}

// ---------------------------------------------------------------------------
// Connexions installées depuis un fichier (.declicplugin) : ajoutées et
// retirées pendant que Declic tourne.

var installedDefs struct {
	sync.RWMutex
	list []ActionDef
	m    map[string]*ActionDef
}

// defFor : la définition d'une étape (intégrée, ou d'une connexion installée).
func defFor(t string) (*ActionDef, bool) {
	if d, ok := catalogByType[t]; ok {
		return d, true
	}
	installedDefs.RLock()
	defer installedDefs.RUnlock()
	d, ok := installedDefs.m[t]
	return d, ok
}

// fullCatalog : toutes les étapes, connexions installées comprises.
func fullCatalog() []ActionDef {
	installedDefs.RLock()
	defer installedDefs.RUnlock()
	if len(installedDefs.list) == 0 {
		return catalog
	}
	return append(append([]ActionDef(nil), catalog...), installedDefs.list...)
}

func (ps *Plugins) rebuildDefsLocked() {
	var impls []pluginImpl
	for _, id := range ps.order {
		if e := ps.entries[id]; e != nil && e.impl.Manifest().Installed {
			impls = append(impls, e.impl)
		}
	}
	list := pluginDefs(impls)
	for i := range list {
		if list[i].Fields == nil {
			list[i].Fields = []Field{}
		}
	}
	m := map[string]*ActionDef{}
	for i := range list {
		m[list[i].Type] = &list[i]
	}
	installedDefs.Lock()
	installedDefs.list, installedDefs.m = list, m
	installedDefs.Unlock()
}

// Add ajoute (ou remplace) une connexion installée.
func (ps *Plugins) Add(p pluginImpl) {
	id := p.Manifest().ID
	ps.mu.Lock()
	old := ps.entries[id]
	running := old != nil && old.running
	ps.mu.Unlock()
	if running {
		old.impl.Stop()
	}
	ps.mu.Lock()
	if old == nil {
		ps.order = append(ps.order, id)
	}
	ps.entries[id] = &pluginEntry{impl: p, status: "off", states: map[string]string{}}
	ps.rebuildDefsLocked()
	ps.mu.Unlock()
	ps.apply(id)
}

// Remove retire une connexion installée (ses réglages sont oubliés).
func (ps *Plugins) Remove(id string) error {
	ps.mu.Lock()
	e := ps.entries[id]
	if e == nil || !e.impl.Manifest().Installed {
		ps.mu.Unlock()
		return errors.New(T("connexion intégrée : elle ne se retire pas"))
	}
	running := e.running
	e.running = false
	delete(ps.entries, id)
	delete(ps.conf, id)
	for i, x := range ps.order {
		if x == id {
			ps.order = append(ps.order[:i:i], ps.order[i+1:]...)
			break
		}
	}
	ps.rebuildDefsLocked()
	err := ps.saveLocked()
	ps.mu.Unlock()
	if running {
		e.impl.Stop()
	}
	return err
}

// Widget : un widget déclaré par une connexion (« obs.scenes »).
func (ps *Plugins) Widget(full string) (*PluginWidget, *PluginManifest, bool) {
	if ps == nil {
		return nil, nil, false
	}
	id, wid, ok := strings.Cut(full, ".")
	if !ok {
		return nil, nil, false
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	e := ps.entries[id]
	if e == nil {
		return nil, nil, false
	}
	m := e.impl.Manifest()
	for i := range m.Widgets {
		if m.Widgets[i].ID == wid {
			return &m.Widgets[i], m, true
		}
	}
	return nil, nil, false
}

// LauncherExt : une extension du mini-lanceur d'une connexion activée.
type LauncherExt struct {
	Plugin string `json:"plugin"`
	Name   string `json:"pluginName"`
	PluginLauncher
}

func (ps *Plugins) LauncherExts() []LauncherExt {
	if ps == nil {
		return nil
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var out []LauncherExt
	for _, id := range ps.order {
		e := ps.entries[id]
		if e == nil || !e.running {
			continue
		}
		m := e.impl.Manifest()
		for _, l := range m.Launcher {
			out = append(out, LauncherExt{Plugin: id, Name: m.Name, PluginLauncher: l})
		}
	}
	return out
}

// devDocFiles : l'exemple et le guide pour créer une connexion, en français
// ou en anglais (toute autre langue de l'interface).
func devDocFiles(lang string) []string {
	if lang == "fr" {
		return []string{"exemple.declicplugin", "CONNEXIONS.md"}
	}
	return []string{"example.declicplugin", "CONNECTIONS.md"}
}
