package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Bac à ingrédients : une languette au bord de l'écran où déposer fichiers,
// textes et images venus de n'importe où, avant de tout confier à un
// raccourci. Les fichiers ne bougent pas : le bac retient leur chemin. Une
// image déposée sans fichier est enregistrée dans le dossier du bac.

type BasketItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // file, text
	Path string `json:"path,omitempty"`
	Text string `json:"text,omitempty"`
	At   int64  `json:"at"`
}

const maxBasket = 200

type basketStore struct {
	mu    sync.Mutex
	dir   string
	list  []BasketItem
	watch func(n int) // compteur de la languette
}

func newBasket(dir string) *basketStore {
	b := &basketStore{dir: dir}
	if loadJSON(b.file(), &b.list) != nil {
		b.list = nil
	}
	return b
}

func (b *basketStore) file() string { return filepath.Join(b.dir, "bac.json") }

func (b *basketStore) items() []BasketItem {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]BasketItem{}, b.list...)
}

// change applique f à la liste, l'enregistre et met le compteur à jour.
func (b *basketStore) change(f func([]BasketItem) []BasketItem) error {
	b.mu.Lock()
	b.list = f(b.list)
	data, err := json.Marshal(b.list)
	if err == nil {
		err = writeFileAtomic(b.file(), data)
	}
	n, watch := len(b.list), b.watch
	b.mu.Unlock()
	if watch != nil {
		watch(n)
	}
	return err
}

// add ajoute des fichiers et un texte ; renvoie le nombre d'ajouts.
func (b *basketStore) add(paths []string, text string) (int, error) {
	n, full := 0, false
	err := b.change(func(l []BasketItem) []BasketItem {
		put := func(it BasketItem) {
			for _, x := range l {
				if x.Kind == it.Kind && strings.EqualFold(x.Path, it.Path) && x.Text == it.Text {
					return // déjà dedans
				}
			}
			if len(l) >= maxBasket {
				full = true
				return
			}
			it.ID, it.At = newID(), time.Now().UnixMilli()
			l = append(l, it)
			n++
		}
		for _, p := range paths {
			if p = cleanPath(p); p != "" {
				if _, err := os.Stat(p); err == nil {
					put(BasketItem{Kind: "file", Path: p})
				}
			}
		}
		if strings.TrimSpace(text) != "" && len(text) <= 1<<20 {
			put(BasketItem{Kind: "text", Text: text})
		}
		return l
	})
	if err == nil && full {
		err = errors.New(T("le bac est plein (200 éléments)"))
	}
	return n, err
}

// addImage enregistre une image sans fichier, puis la met dans le bac.
func (b *basketStore) addImage(data []byte, name string) error {
	p, err := saveBasketImage(b.dir, data, name)
	if err != nil {
		return err
	}
	_, err = b.add([]string{p}, "")
	return err
}

func saveBasketImage(dir string, data []byte, name string) (string, error) {
	dir = filepath.Join(dir, "bac")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if name = basketFileName(name); name == "" {
		name = "Image " + time.Now().Format("2006-01-02 15.04.05") + ".png"
	}
	p := uniquePath(dir, name)
	return p, os.WriteFile(p, data, 0o644)
}

func (b *basketStore) remove(id string) error {
	return b.change(func(l []BasketItem) []BasketItem {
		out := l[:0:0]
		for _, x := range l {
			if id != "" && x.ID != id {
				out = append(out, x)
			}
		}
		return out
	})
}

// content : une ligne par élément, les chemins tels quels.
func (b *basketStore) content(kind string) string {
	var out []string
	for _, x := range b.items() {
		if kind != "" && kind != "all" && x.Kind != kind {
			continue
		}
		if x.Kind == "file" {
			if _, err := os.Stat(x.Path); err != nil {
				continue // déplacé ou supprimé depuis
			}
			out = append(out, x.Path)
		} else {
			out = append(out, x.Text)
		}
	}
	return strings.Join(out, "\n")
}

var catalogBasket = []ActionDef{
	{Type: "basket", Name: "Bac à ingrédients", Category: catFiles, Glyph: "paste",
		Description: "Récupère ce qui a été déposé dans le bac au bord de l'écran, y ajoute quelque chose, ou le vide. Vider le bac ne supprime aucun fichier.",
		Produces:    true, Summary: "{op}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "get", Options: opts("get", "Obtenir le contenu", "take", "Obtenir le contenu, puis vider", "add", "Ajouter au bac", "clear", "Vider le bac")},
			{Key: "kind", Label: "Garder", Kind: "select", Default: "all", Options: opts("all", "Tout", "file", "Les fichiers", "text", "Les textes")},
			{Key: "items", Label: "À ajouter (fichiers, un par ligne, ou texte)", Kind: "textarea", Template: true, Default: "{{résultat}}"},
		}},
}

func (e *Engine) execBasket(a Action, def *ActionDef, rc *runCtx) (string, error) {
	switch param(a, def, "op") {
	case "add":
		v := rc.expand(param(a, def, "items"))
		if paths := existingPaths(v); len(paths) > 0 {
			_, err := e.basket.add(paths, "")
			return v, err
		}
		_, err := e.basket.add(nil, v)
		return v, err
	case "clear":
		return "", e.basket.remove("")
	}
	out := e.basket.content(param(a, def, "kind"))
	if param(a, def, "op") == "take" {
		return out, e.basket.remove("")
	}
	return out, nil
}

// existingPaths : la liste si chaque ligne est un fichier qui existe, sinon nil.
func existingPaths(v string) []string {
	l := pathList(v)
	for _, p := range l {
		if _, err := os.Stat(p); err != nil || !filepath.IsAbs(p) {
			return nil
		}
	}
	return l
}

// basketFromClipboard met la sélection copiée (ou l'image) dans le bac.
func (a *App) basketFromClipboard() (int, error) {
	if files, err := plat.ClipboardFiles(); err == nil && len(files) > 0 {
		return a.engine.basket.add(files, "")
	}
	if t, err := plat.ClipboardGet(); err == nil && strings.TrimSpace(t) != "" {
		if plat.ClipboardSensitive() {
			return 0, errors.New(T("ce texte est protégé (mot de passe) : il ne va pas dans le bac"))
		}
		return a.engine.basket.add(nil, t)
	}
	if img, err := plat.ClipboardImagePNG(); err == nil && len(img) > 0 {
		return 1, a.engine.basket.addImage(img, "")
	}
	return 0, errors.New(T("le presse-papier est vide"))
}

// applyBasket affiche ou retire la languette selon les réglages.
func (a *App) applyBasket() {
	cfg := a.store.Config()
	b := a.engine.basket
	if !cfg.Basket {
		b.mu.Lock()
		b.watch = nil
		b.mu.Unlock()
		plat.BasketTab(false, BasketLook{}, BasketDrop{})
		return
	}
	b.mu.Lock()
	b.watch = plat.BasketCount
	n := len(b.list)
	b.mu.Unlock()
	plat.BasketTab(true, basketLook(cfg.BasketSide, cfg.BasketShow, cfg.BasketScreen), BasketDrop{
		Files: func(p []string) { _, err := b.add(p, ""); basketErr(err) },
		Text:  func(s string) { _, err := b.add(nil, s); basketErr(err) },
		Image: func(d []byte, name string) { basketErr(b.addImage(d, name)) },
		Click: func() { plat.ShowPopup(a.editorURL() + "basket") },
		Hover: func() { plat.ShowPopup(a.editorURL() + "basket?auto=1") },
	})
	plat.BasketCount(n)
}

func basketErr(err error) {
	if err != nil {
		plat.Notify(T("Bac à ingrédients"), T(err.Error()))
	}
}

// BasketDrop : ce que la languette transmet.
type BasketDrop struct {
	Files func([]string)
	Text  func(string)
	Image func(data []byte, name string)
	Click func()
	Hover func() // la souris au bord ouvre le bac (il se referme quand elle s'en va)
}

// BasketLook : où et comment la languette se montre.
type BasketLook struct {
	Edge  string // left, right, top, bottom
	At    int    // -1 au début du bord (haut ou gauche), 0 au milieu, 1 à la fin
	Show  string // "", hover, open
	Mouse bool   // sur l'écran où est la souris
}

// basketSpots : les douze emplacements, bord puis position sur ce bord.
var basketSpots = map[string]BasketLook{
	"": {Edge: "right"}, "right-top": {Edge: "right", At: -1}, "right-bottom": {Edge: "right", At: 1},
	"left": {Edge: "left"}, "left-top": {Edge: "left", At: -1}, "left-bottom": {Edge: "left", At: 1},
	"top": {Edge: "top"}, "top-left": {Edge: "top", At: -1}, "top-right": {Edge: "top", At: 1},
	"bottom": {Edge: "bottom"}, "bottom-left": {Edge: "bottom", At: -1}, "bottom-right": {Edge: "bottom", At: 1},
}

func basketLook(spot, show, screen string) BasketLook {
	l, ok := basketSpots[spot]
	if !ok {
		l = basketSpots[""]
	}
	if show == "hover" || show == "open" {
		l.Show = show
	}
	l.Mouse = screen == "mouse"
	return l
}

type box struct{ X0, Y0, X1, Y1 int }

// rect : la languette dans la zone area ; long le long du bord, deep vers l'intérieur.
func (l BasketLook) rect(area box, long, deep int) box {
	put := func(a, b int) int {
		switch l.At {
		case -1:
			return a
		case 1:
			return b - long
		}
		return (a + b - long) / 2
	}
	switch l.Edge {
	case "left":
		y := put(area.Y0, area.Y1)
		return box{area.X0, y, area.X0 + deep, y + long}
	case "top":
		x := put(area.X0, area.X1)
		return box{x, area.Y0, x + long, area.Y0 + deep}
	case "bottom":
		x := put(area.X0, area.X1)
		return box{x, area.Y1 - deep, x + long, area.Y1}
	}
	y := put(area.Y0, area.Y1)
	return box{area.X1 - deep, y, area.X1, y + long}
}

// touched : la souris est-elle poussée contre l'écran, là où est la languette ?
// screen est l'écran entier (la barre des tâches compte), tab la languette sortie.
func (l BasketLook) touched(screen, tab box, x, y int) bool {
	const edge = 2 // pixels contre le bord
	if x < screen.X0 || x >= screen.X1 || y < screen.Y0 || y >= screen.Y1 {
		return false
	}
	// Dans un angle, le coin même de l'écran compte aussi.
	if l.At != 0 {
		cx, cy := screen.X0, screen.Y0
		if l.Edge == "right" || ((l.Edge == "top" || l.Edge == "bottom") && l.At == 1) {
			cx = screen.X1 - 1
		}
		if l.Edge == "bottom" || ((l.Edge == "left" || l.Edge == "right") && l.At == 1) {
			cy = screen.Y1 - 1
		}
		if max(x-cx, cx-x) <= edge && max(y-cy, cy-y) <= edge {
			return true
		}
	}
	switch l.Edge {
	case "left":
		return x <= screen.X0+edge && y >= tab.Y0 && y < tab.Y1
	case "top":
		return y <= screen.Y0+edge && x >= tab.X0 && x < tab.X1
	case "bottom":
		return y >= screen.Y1-1-edge && x >= tab.X0 && x < tab.X1
	}
	return x >= screen.X1-1-edge && y >= tab.Y0 && y < tab.Y1
}

func (a *App) basketRoutes(api *http.ServeMux) {
	type tool struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Glyph string `json:"glyph"`
		Color string `json:"color"`
		Fit   bool   `json:"fit"` // attend une entrée
	}
	api.HandleFunc("GET /api/basket", func(w http.ResponseWriter, r *http.Request) {
		tools := []tool{}
		for _, sc := range a.store.List() {
			if len(sc.Actions) > 0 {
				tools = append(tools, tool{sc.ID, sc.Name, sc.Glyph, sc.Color, takesInput(sc)})
			}
		}
		writeJSON(w, 200, map[string]any{"items": a.engine.basket.items(), "tools": tools})
	})
	api.HandleFunc("POST /api/basket", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Paths     []string
			Text      string
			Clipboard bool
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, "contenu illisible")
			return
		}
		var n int
		var err error
		if body.Clipboard {
			n, err = a.basketFromClipboard()
		} else {
			n, err = a.engine.basket.add(body.Paths, body.Text)
		}
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]int{"added": n})
	})
	api.HandleFunc("DELETE /api/basket", func(w http.ResponseWriter, r *http.Request) { // ?id= ; sans id : tout
		if err := a.engine.basket.remove(r.URL.Query().Get("id")); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/basket/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID    string
			Empty bool
		}
		_ = readJSON(r, &body)
		sc, ok := a.store.Get(body.ID)
		if !ok {
			writeErr(w, 404, "raccourci introuvable")
			return
		}
		rep := a.engine.Run(sc, a.engine.basket.content(""), "bac")
		if rep.OK && !rep.Cancelled && body.Empty {
			_ = a.engine.basket.remove("")
		}
		writeJSON(w, 200, rep)
	})
	api.HandleFunc("POST /api/basket/copy", func(w http.ResponseWriter, r *http.Request) {
		b := a.engine.basket
		var err error
		if files := pathList(b.content("file")); len(files) > 0 {
			err = plat.ClipboardSetFiles(files)
		} else {
			err = plat.ClipboardSet(b.content("text"))
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// takesInput : le raccourci se sert de ce qu'on lui donne.
func takesInput(sc *Shortcut) bool {
	if sc.Menu != nil {
		return true
	}
	for i, a := range sc.Actions {
		if i == 0 && (a.Type == "ask" || a.Type == "choose_file") {
			return true
		}
		for _, v := range a.Params {
			if strings.Contains(v, "{{entrée}}") || strings.Contains(v, "{{fichier") {
				return true
			}
		}
	}
	return false
}

// basketFileName : le nom proposé par la source, sans chemin ni caractère interdit.
func basketFileName(n string) string {
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	n = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, n)
	if r := []rune(n); len(r) > 120 {
		n = string(r[len(r)-120:])
	}
	return strings.Trim(n, " .")
}
