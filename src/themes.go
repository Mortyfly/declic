package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Thèmes : un fichier .declictheme décrit des couleurs, un arrondi, une
// police et un effet de fenêtre (transparence floutée). Rien d'autre : pas
// d'adresse, pas de CSS libre, donc un thème partagé ne peut ni charger
// quoi que ce soit ni changer la mise en page.

type ThemeColors struct {
	Accent     string `json:"accent,omitempty"`
	Background string `json:"background,omitempty"`
	Surface    string `json:"surface,omitempty"`
	Text       string `json:"text,omitempty"`
	Muted      string `json:"muted,omitempty"`
	Line       string `json:"line,omitempty"`
}

func (c ThemeColors) empty() bool { return c == ThemeColors{} }

type Theme struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Author      string       `json:"author,omitempty"`
	Version     string       `json:"version,omitempty"`
	Description string       `json:"description,omitempty"`
	Base        string       `json:"base,omitempty"` // auto (suit Windows), light, dark
	Colors      ThemeColors  `json:"colors"`
	DarkColors  *ThemeColors `json:"darkColors,omitempty"` // base auto : couleurs en mode sombre
	Effect      string       `json:"effect,omitempty"`     // none, acrylic (verre flouté), mica
	Opacity     float64      `json:"opacity,omitempty"`    // opacité du fond avec un effet (0,15 à 1)
	Radius      *int         `json:"radius,omitempty"`     // arrondi des cartes et boutons, en px
	Font        string       `json:"font,omitempty"`       // police installée sur le PC
	Builtin     bool         `json:"builtin,omitempty"`    // fourni avec Declic (rempli par Declic)
}

const themeExt = ".declictheme"

var (
	themeIDPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,29}$`)
	themeFontPattern = regexp.MustCompile(`^[\p{L}0-9 \-]{1,40}$`)
	themeHex3        = regexp.MustCompile(`^#[0-9a-f]{3}$`)
	themeHex6        = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

func normHex(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	if themeHex3.MatchString(s) {
		return "#" + strings.Repeat(s[1:2], 2) + strings.Repeat(s[2:3], 2) + strings.Repeat(s[3:4], 2), true
	}
	return s, themeHex6.MatchString(s)
}

func (c *ThemeColors) clean() error {
	for _, f := range []struct {
		name string
		v    *string
	}{{"accent", &c.Accent}, {"background", &c.Background}, {"surface", &c.Surface}, {"text", &c.Text}, {"muted", &c.Muted}, {"line", &c.Line}} {
		h, ok := normHex(*f.v)
		if !ok {
			return fmt.Errorf(T("couleur « %s » invalide : #rrggbb attendu"), f.name)
		}
		*f.v = h
	}
	return nil
}

// parseTheme lit et vérifie un fichier de thème.
func parseTheme(data []byte) (Theme, error) {
	var t Theme
	if len(data) > 64<<10 {
		return t, errors.New(T("fichier de thème trop gros"))
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return t, errors.New(T("fichier de thème illisible (JSON attendu)"))
	}
	t.Builtin = false
	t.ID = strings.ToLower(strings.TrimSpace(t.ID))
	t.Name = strings.TrimSpace(t.Name)
	if !themeIDPattern.MatchString(t.ID) {
		return t, errors.New(T("id du thème : minuscules, chiffres et tirets (2 à 30)"))
	}
	if t.Name == "" || len([]rune(t.Name)) > 40 {
		return t, errors.New(T("nom du thème : 1 à 40 caractères"))
	}
	clip := func(s string, n int) string {
		s = strings.TrimSpace(s)
		if r := []rune(s); len(r) > n {
			return string(r[:n])
		}
		return s
	}
	t.Author, t.Version, t.Description = clip(t.Author, 40), clip(t.Version, 20), clip(t.Description, 200)
	switch t.Base {
	case "", "auto":
		t.Base = "auto"
	case "light", "dark":
	default:
		return t, errors.New(T("base du thème : auto, light ou dark"))
	}
	if err := t.Colors.clean(); err != nil {
		return t, err
	}
	if t.DarkColors != nil {
		if err := t.DarkColors.clean(); err != nil {
			return t, err
		}
		if t.DarkColors.empty() || t.Base != "auto" {
			t.DarkColors = nil
		}
	}
	switch t.Effect {
	case "", "none":
		t.Effect, t.Opacity = "", 0
	case "acrylic", "mica":
		if t.Opacity == 0 || math.IsNaN(t.Opacity) {
			t.Opacity = 0.6
		}
		t.Opacity = math.Round(math.Min(1, math.Max(0.15, t.Opacity))*100) / 100
	default:
		return t, errors.New(T("effet du thème : none, acrylic ou mica"))
	}
	if t.Radius != nil {
		r := min(max(*t.Radius, 0), 20)
		t.Radius = &r
	}
	t.Font = strings.TrimSpace(t.Font)
	if t.Font != "" && !themeFontPattern.MatchString(t.Font) {
		return t, errors.New(T("police du thème : un nom de police, sans guillemets"))
	}
	return t, nil
}

// ---------------------------------------------------------------------------
// Thèmes fournis et thèmes de l'utilisateur.

type themeStore struct {
	mu  sync.Mutex
	dir string
}

var themes = &themeStore{}

func (ts *themeStore) folder() string {
	if ts.dir != "" {
		return ts.dir
	}
	return filepath.Join(dataDir(), "themes")
}

func builtinThemes() []Theme {
	var out []Theme
	ents, _ := fs.ReadDir(webFS, "web/themes")
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), themeExt) {
			continue
		}
		b, err := webFS.ReadFile("web/themes/" + e.Name())
		if err != nil {
			continue
		}
		t, err := parseTheme(b)
		if err != nil {
			logf("thème fourni %s : %v", e.Name(), err)
			continue
		}
		t.Builtin = true
		out = append(out, t)
	}
	return out
}

func (ts *themeStore) userThemes() []Theme {
	var out []Theme
	ents, _ := os.ReadDir(ts.folder())
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), themeExt) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(ts.folder(), e.Name()))
		if err != nil {
			continue
		}
		if t, err := parseTheme(b); err == nil {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (ts *themeStore) List() []Theme {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append(builtinThemes(), ts.userThemes()...)
}

func (ts *themeStore) Get(id string) (Theme, bool) {
	if id == "" {
		return Theme{}, false
	}
	for _, t := range ts.List() {
		if t.ID == id {
			return t, true
		}
	}
	return Theme{}, false
}

// Save ajoute ou remplace un thème de l'utilisateur (jamais un thème fourni).
func (ts *themeStore) Save(data []byte) (Theme, error) {
	t, err := parseTheme(data)
	if err != nil {
		return t, err
	}
	for _, b := range builtinThemes() {
		if b.ID == t.ID {
			return t, fmt.Errorf(T("« %s » est un thème fourni avec Declic : changer son id"), t.ID)
		}
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if err := os.MkdirAll(ts.folder(), 0o755); err != nil {
		return t, err
	}
	b, _ := json.MarshalIndent(t, "", "  ")
	return t, writeFileAtomic(filepath.Join(ts.folder(), t.ID+themeExt), append(b, '\n'))
}

func (ts *themeStore) Delete(id string) error {
	if !themeIDPattern.MatchString(id) {
		return errors.New(T("thème introuvable"))
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	err := os.Remove(filepath.Join(ts.folder(), id+themeExt))
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(T("thème introuvable"))
	}
	return err
}

// ---------------------------------------------------------------------------
// Feuille de style d'un thème.

// Couleurs de Windows 11 quand le thème n'en donne pas.
var themeDefaults = map[string]map[string]ThemeColors{
	"app": {
		"light": {Background: "#f3f3f3", Surface: "#ffffff", Text: "#1a1a1a", Muted: "#5f5f5f", Line: "#e5e5e5"},
		"dark":  {Background: "#202020", Surface: "#2d2d2d", Text: "#ffffff", Muted: "#c5c5c5", Line: "#1d1d1d"},
	},
	"launcher": {
		"light": {Background: "#f3f3f3", Surface: "#fbfbfb", Text: "#1a1a1a", Muted: "#5f5f5f", Line: "#e5e5e5"},
		"dark":  {Background: "#202020", Surface: "#2d2d2d", Text: "#ffffff", Muted: "#c5c5c5", Line: "#1d1d1d"},
	},
}

func pick(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// inkOn : texte lisible sur une couleur (noir ou blanc).
func inkOn(hex string) string {
	if len(hex) != 7 {
		return "#ffffff"
	}
	v, _ := strconv.ParseUint(hex[1:], 16, 32)
	lin := func(c uint64) float64 {
		x := float64(c) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(v>>16&255) + 0.7152*lin(v>>8&255) + 0.0722*lin(v&255)
	if l > 0.179 { // là où noir et blanc contrastent autant
		return "#000000"
	}
	return "#ffffff"
}

func mix(a string, pct int, b string) string {
	return fmt.Sprintf("color-mix(in srgb, %s %d%%, %s)", a, pct, b)
}

func alpha(c string, a float64) string {
	if a >= 1 {
		return c
	}
	return mix(c, int(math.Round(a*100)), "transparent")
}

// themeVars : les variables CSS d'une page pour un jeu de couleurs.
func themeVars(t Theme, target, scheme string, c ThemeColors, effect bool) []string {
	d := themeDefaults[target][scheme]
	bg, sf, tx := pick(c.Background, d.Background), pick(c.Surface, d.Surface), pick(c.Text, d.Text)
	op := 1.0
	if effect {
		op = t.Opacity
	}
	var v []string
	add := func(k, val string) { v = append(v, "--"+k+":"+val) }
	if target == "app" {
		if c.Background != "" || effect {
			add("bg", alpha(bg, op))
			layer := "#f9f9f9"
			if scheme == "dark" {
				layer = "#272727"
			}
			if c.Background != "" || c.Surface != "" {
				layer = mix(bg, 55, sf)
			}
			// Le calque de contenu se pose sur le fond : avec un effet, il
			// ajoute juste un voile, sinon les opacités s'additionnent.
			la := 1.0
			if effect {
				la = math.Min(1, 0.12/math.Max(0.05, 1-op))
			}
			add("layer", alpha(layer, la))
		}
		if c.Surface != "" || effect {
			add("surface", alpha(sf, math.Min(1, op+0.3)))
			add("flyout", sf)
		}
		if c.Surface != "" || c.Text != "" {
			add("surface-2", mix(sf, 95, tx))
			add("surface-3", mix(sf, 89, tx))
			add("ctl", sf)
			add("ctl-hover", mix(sf, 95, tx))
			add("ctl-press", mix(sf, 91, tx))
		}
		if c.Text != "" {
			add("ink", tx)
			add("ink-2", mix(tx, 85, sf))
			add("focus", tx)
			add("stroke-strong", mix(tx, 50, sf))
		}
		if c.Muted != "" {
			add("muted", c.Muted)
		}
		if c.Line != "" {
			add("line", c.Line)
			add("line-strong", mix(c.Line, 75, tx))
			add("ctl-stroke", c.Line)
			add("ctl-stroke-bottom", mix(c.Line, 80, tx))
		}
		if c.Accent != "" {
			add("accent", c.Accent)
			add("accent-soft", mix(c.Accent, 14, sf))
			add("accent-ink", inkOn(c.Accent))
		}
		if t.Radius != nil {
			r := *t.Radius
			add("r-s", strconv.Itoa((r+1)/2)+"px")
			add("r", strconv.Itoa(r)+"px")
			add("r-l", strconv.Itoa(r)+"px")
		}
		if t.Font != "" {
			add("font", strconv.Quote(t.Font)+", \"Segoe UI Variable Text\", \"Segoe UI\", system-ui, sans-serif")
			add("font-display", strconv.Quote(t.Font)+", \"Segoe UI Variable Display\", \"Segoe UI\", system-ui, sans-serif")
		}
	} else {
		if c.Background != "" || effect {
			add("bg", alpha(bg, op))
		}
		if c.Surface != "" || effect {
			add("surface", alpha(sf, math.Min(1, op+0.25)))
		}
		if c.Text != "" {
			add("ink", tx)
			add("hover", alpha(tx, 0.05))
			add("selbg", alpha(tx, 0.08))
		}
		if c.Muted != "" {
			add("muted", c.Muted)
		}
		if c.Line != "" {
			add("line", c.Line)
			add("strong", mix(c.Line, 60, tx))
		}
		if c.Accent != "" {
			add("accent", c.Accent)
			add("accent-soft", mix(c.Accent, 18, "transparent"))
		}
		if t.Radius != nil {
			add("r", strconv.Itoa(*t.Radius)+"px")
		}
		if t.Font != "" {
			add("font", strconv.Quote(t.Font)+", \"Segoe UI Variable Text\", \"Segoe UI\", system-ui, sans-serif")
		}
	}
	if t.Base == "light" || t.Base == "dark" {
		v = append(v, "color-scheme:"+t.Base)
	}
	return v
}

// themeSel passe devant les règles de la page (:root[data-scheme=dark]…).
const themeSel = ":root:root:root"

// themeCSS : la feuille de style d'un thème pour l'appli (target "app") ou
// le mini-lanceur ("launcher"). effectOK : la fenêtre peut être transparente.
func themeCSS(t Theme, target string, effectOK bool) string {
	if t.ID == "" {
		return ""
	}
	effect := t.Effect != "" && effectOK
	block := func(sel, scheme string, c ThemeColors) string {
		v := themeVars(t, target, scheme, c, effect)
		if len(v) == 0 {
			return ""
		}
		return sel + "{" + strings.Join(v, ";") + "}"
	}
	var b strings.Builder
	switch t.Base {
	case "light", "dark":
		b.WriteString(block(themeSel, t.Base, t.Colors))
	default:
		dark := t.Colors
		if t.DarkColors != nil {
			dark = *t.DarkColors
		}
		b.WriteString(block(themeSel, "light", t.Colors))
		if s := block(themeSel+":not([data-scheme=light])", "dark", dark); s != "" {
			b.WriteString("@media (prefers-color-scheme: dark){" + s + "}")
		}
	}
	if effect {
		b.WriteString("html.fx body{background:var(--bg)}")
	}
	return b.String()
}

// Thème choisi pour une cible : celui du mini-lanceur, sinon celui de l'appli.
func (a *App) themeFor(target string) Theme {
	c := a.store.Config()
	id := c.Theme
	// Effet console : le mini-lanceur prend l'écran des widgets, sans thème.
	if target == "launcher" && c.LauncherLook == "lcd" {
		return Theme{}
	}
	if target == "launcher" && c.LauncherTheme != "" {
		id = c.LauncherTheme
		if id == "default" {
			return Theme{}
		}
	}
	t, _ := themes.Get(id)
	return t
}

// themeScheme : clair ou sombre imposé par le thème ("" = suit Windows).
func themeScheme(t Theme) string {
	if t.Base == "light" || t.Base == "dark" {
		return t.Base
	}
	return ""
}

// themeHead : ce qui s'ajoute dans <head> d'une page.
func (a *App) themeHead(target string) string {
	t := a.themeFor(target)
	css := themeCSS(t, target, effectSupported())
	var b strings.Builder
	if sc := themeScheme(t); sc != "" || (t.Effect != "" && effectSupported()) {
		b.WriteString("<script>")
		if sc != "" {
			b.WriteString("document.documentElement.dataset.scheme=" + strconv.Quote(sc) + ";")
		}
		if t.Effect != "" && effectSupported() {
			b.WriteString("document.documentElement.classList.add('fx');")
		}
		b.WriteString("</script>")
	}
	b.WriteString(`<style id="declic-theme">` + strings.ReplaceAll(css, "</", "<\\/") + `</style>`)
	// Effet console posé avant le premier affichage (pas d'éclair de l'autre style).
	if c := a.store.Config(); target == "launcher" && c.LauncherLook == "lcd" {
		b.WriteString(`<script>document.documentElement.dataset.look="lcd";`)
		if c.LauncherScreen != "" {
			b.WriteString(`document.documentElement.dataset.scr=` + strconv.Quote(c.LauncherScreen) + `;`)
		}
		b.WriteString(`</script>`)
	}
	return b.String()
}

// WindowStyle : ce que la fenêtre (processus à part) doit savoir avant de
// créer sa vue : effet, clair ou sombre, couleur de fond.
type WindowStyle struct {
	Effect string `json:"effect,omitempty"`
	Dark   bool   `json:"dark"`
	BG     string `json:"bg"` // #rrggbb
	// Mini-lanceur : ne pas endormir la vue cachée (réglage de secours).
	KeepAwake bool `json:"keepAwake,omitempty"`
}

func (a *App) windowStyle(target string) WindowStyle {
	t := a.themeFor(target)
	dark := systemDark()
	if sc := themeScheme(t); sc != "" {
		dark = sc == "dark"
	}
	scheme := "light"
	c := t.Colors
	if dark {
		scheme = "dark"
		if t.DarkColors != nil {
			c = *t.DarkColors
		}
	}
	ws := WindowStyle{Dark: dark, BG: pick(c.Background, themeDefaults[target][scheme].Background)}
	if t.Effect != "" && effectSupported() {
		ws.Effect = t.Effect
	}
	ws.KeepAwake = target == "launcher" && a.store.Config().LauncherKeepAwake
	return ws
}

// ---------------------------------------------------------------------------
// API.

func (a *App) themeRoutes(mux, api *http.ServeMux) {
	// Sans secret : lu par la fenêtre avant d'afficher la page (aucune donnée).
	mux.HandleFunc("GET /theme/window", func(w http.ResponseWriter, r *http.Request) {
		target := "app"
		if r.URL.Query().Get("for") == "launcher" {
			target = "launcher"
		}
		writeJSON(w, 200, a.windowStyle(target))
	})
	api.HandleFunc("GET /api/themes", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"themes": themes.List(), "effectSupported": effectSupported()})
	})
	api.HandleFunc("POST /api/themes", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 128<<10))
		t, err := themes.Save(b)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		a.themeChanged(t.ID)
		writeJSON(w, 200, t)
	})
	api.HandleFunc("POST /api/themes/check", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 128<<10))
		t, err := parseTheme(b)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		_, exists := themes.Get(t.ID)
		writeJSON(w, 200, map[string]any{"theme": t, "exists": exists})
	})
	api.HandleFunc("DELETE /api/themes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := themes.Delete(id); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if c := a.store.Config(); c.Theme == id || c.LauncherTheme == id {
			_ = a.store.UpdateConfig(func(c *Config) {
				if c.Theme == id {
					c.Theme = ""
				}
				if c.LauncherTheme == id {
					c.LauncherTheme = ""
				}
			})
		}
		a.themeChanged(id)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// Documentation et exemple, pour créer des thèmes à partager.
	api.HandleFunc("POST /api/themes/doc", func(w http.ResponseWriter, r *http.Request) {
		dir := filepath.Join(plat.KnownFolder("downloads"), T("Declic - créer un thème"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		ex, _ := webFS.ReadFile("web/themes/minuit" + themeExt)
		ex = []byte(strings.Replace(string(ex), `"id": "minuit"`, `"id": "mon-theme"`, 1))
		ex = []byte(strings.Replace(string(ex), `"author": "Declic"`, `"author": ""`, 1))
		for f, b := range map[string][]byte{"THEMES.md": []byte(readWeb("dev/THEMES.md")), "exemple" + themeExt: ex} {
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
		plat.Reveal(filepath.Join(dir, "THEMES.md"))
		writeJSON(w, 200, map[string]string{"path": dir})
	})
	// Exporter : le fichier .declictheme dans Téléchargements, pour le partager.
	api.HandleFunc("POST /api/themes/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		t, ok := themes.Get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, T("thème introuvable"))
			return
		}
		t.Builtin = false
		b, _ := json.MarshalIndent(t, "", "  ")
		dir := plat.KnownFolder("downloads")
		if dir == "" {
			dir = a.store.dir
		}
		_ = os.MkdirAll(dir, 0o755)
		p := uniquePath(dir, sanitizeFilename(t.Name)+themeExt)
		if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		plat.Reveal(p)
		writeJSON(w, 200, map[string]string{"path": p})
	})
	// Feuille de style du thème choisi, ou d'un thème en cours de création.
	api.HandleFunc("POST /api/themes/css", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Target string          `json:"target"`
			Theme  json.RawMessage `json:"theme"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		if body.Target != "launcher" {
			body.Target = "app"
		}
		t := a.themeFor(body.Target)
		if len(body.Theme) > 0 && string(body.Theme) != "null" {
			var err error
			if t, err = parseTheme(body.Theme); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
		}
		writeJSON(w, 200, map[string]any{"css": themeCSS(t, body.Target, effectSupported()), "scheme": themeScheme(t),
			"effect": map[bool]string{true: t.Effect}[effectSupported()]})
	})
}

// themeChanged : le mini-lanceur se recrée (couleurs et effet de fenêtre)
// si son thème a changé.
func (a *App) themeChanged(id string) {
	c := a.store.Config()
	if id == "" || c.Theme == id || c.LauncherTheme == id {
		plat.ClosePalette()
	}
}
