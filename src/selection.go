package main

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Menu du texte sélectionné : on sélectionne du texte n'importe où, un
// raccourci clavier (Ctrl+Alt+X par défaut) ouvre un petit menu
// d'actions : majuscules, nettoyer, traduire, chercher, envoyer au téléphone…
// Les transformations remplacent la sélection ; le presse-papier est rendu.

const defaultSelectionKey = "ctrl+alt+x"

func (c Config) SelectionHotkey() string {
	switch strings.TrimSpace(c.SelectionKey) {
	case "":
		return defaultSelectionKey
	case "none":
		return ""
	}
	return c.SelectionKey
}

// clipSnapshot garde le presse-papier de l'utilisateur pour le lui rendre.
type clipSnapshot struct {
	text   string
	files  []string
	img    []byte
	secret bool // venait d'un gestionnaire de mots de passe : à rendre tel quel
}

func takeClip() clipSnapshot {
	s := clipSnapshot{secret: plat.ClipboardSensitive()}
	s.text, _ = plat.ClipboardGet()
	if s.text == "" {
		if s.files, _ = plat.ClipboardFiles(); len(s.files) == 0 {
			s.img, _ = plat.ClipboardImagePNG()
		}
	}
	return s
}

func (s clipSnapshot) restore() {
	switch {
	case len(s.files) > 0:
		_ = plat.ClipboardSetFiles(s.files)
	case s.img != nil:
		_ = plat.ClipboardSetImagePNG(s.img)
	case s.secret:
		_ = plat.ClipboardSetSecret(s.text)
	default:
		_ = plat.ClipboardSet(s.text)
	}
}

// pasting : le collage en cours. Des collages rapprochés gardent le même
// presse-papier d'origine ; sinon le second prendrait le texte du premier pour
// celui de l'utilisateur.
var pasting struct {
	mu   sync.Mutex
	snap *clipSnapshot
	text string
	seq  uint32
	gen  int
}

// ours : le presse-papier contient encore le texte collé par Declic.
func pastingOurs(pl Platform) bool {
	if pl.ClipboardSeq() == pasting.seq {
		return true
	}
	t, err := pl.ClipboardGet()
	return err == nil && t == pasting.text
}

// pasteOver colle un texte dans l'appli active. Avec restore, l'ancien contenu
// du presse-papier revient peu après, sauf si autre chose a été copié entre-temps.
func pasteOver(text string, restore bool) error {
	pl := plat
	pasting.mu.Lock()
	defer pasting.mu.Unlock()
	if pasting.snap == nil || !pastingOurs(pl) {
		s := takeClip()
		pasting.snap = &s
	}
	pasting.gen++
	gen := pasting.gen
	if err := pl.ClipboardSet(text); err != nil {
		pasting.snap = nil
		return err
	}
	pasting.text, pasting.seq = text, pl.ClipboardSeq()
	time.Sleep(80 * time.Millisecond)
	err := pl.SendKeys("ctrl+v")
	if !restore {
		pasting.snap = nil
		return err
	}
	time.AfterFunc(600*time.Millisecond, func() { // l'appli a le temps de lire
		pasting.mu.Lock()
		defer pasting.mu.Unlock()
		if pasting.gen != gen || pasting.snap == nil {
			return // un autre collage a pris le relais
		}
		snap := *pasting.snap
		pasting.snap = nil
		if pastingOurs(pl) {
			snap.restore()
		}
	})
	return err
}

type selection struct {
	ID     string
	Text   string
	Window uintptr
	At     time.Time
}

var selMu sync.Mutex
var curSel *selection

// selectionMenu copie la sélection de l'appli active, puis ouvre le menu.
func (a *App) selectionMenu() {
	win := plat.ActiveWindow()
	plat.WaitKeysUp(1500 * time.Millisecond)
	snap := takeClip()
	seq := plat.ClipboardSeq()
	_ = plat.SendKeys(plat.CopyCombo(win))
	text := ""
	for i := 0; i < 25; i++ { // jusqu'à 500 ms pour que l'appli copie
		time.Sleep(20 * time.Millisecond)
		if plat.ClipboardSeq() != seq {
			time.Sleep(30 * time.Millisecond)
			text, _ = plat.ClipboardGet()
			break
		}
	}
	snap.restore()
	if strings.TrimSpace(text) == "" {
		plat.Notify(appName, "Sélectionner d'abord un texte, puis refaire le raccourci.")
		return
	}
	selMu.Lock()
	curSel = &selection{ID: randomHex(8), Text: text, Window: win, At: time.Now()}
	selMu.Unlock()
	plat.ShowPalette(a.editorURL() + "palette")
}

func pendingSelection(id string) (*selection, bool) {
	selMu.Lock()
	defer selMu.Unlock()
	if curSel == nil || time.Since(curSel.At) > 10*time.Minute || (id != "" && curSel.ID != id) {
		return nil, false
	}
	return curSel, true
}

// SelAction : une action du menu (intégrée ou raccourci de l'utilisateur).
type SelAction struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Glyph   string `json:"glyph"`
	Color   string `json:"color"`
	Replace bool   `json:"replace,omitempty"` // remplace la sélection
}

var selActions = []SelAction{
	{"upper", "MAJUSCULES", "edit", "#5856D6", true},
	{"lower", "minuscules", "edit", "#5856D6", true},
	{"title", "Majuscule Au Début", "edit", "#5856D6", true},
	{"sentence", "Majuscule en début de phrase", "edit", "#5856D6", true},
	{"clean", "Nettoyer les espaces et retours", "paste", "#30B0C7", true},
	{"plain", "Coller sans mise en forme", "paste", "#30B0C7", true},
	{"search", "Chercher sur le web", "search", "#007AFF", false},
	{"tr-fr", "Traduire en français", "globe", "#34C759", false},
	{"tr-en", "Traduire en anglais", "globe", "#34C759", false},
	{"phone", "Envoyer au téléphone", "phone", "#FF9500", false},
	{"qr", "QR code", "phone", "#8E8E93", false},
	{"count", "Compter les mots", "document", "#8E8E93", false},
	{"open", "Ouvrir le lien", "link", "#007AFF", false},
}

func (a *App) selActionsFor(text string) []SelAction {
	out := []SelAction{}
	isURL := urlInText.MatchString(strings.TrimSpace(text)) && !strings.ContainsAny(strings.TrimSpace(text), " \n")
	for _, s := range selActions {
		if s.ID == "open" && !isURL {
			continue
		}
		out = append(out, s)
	}
	for _, sc := range a.store.List() {
		if sc.SelMenu {
			out = append(out, SelAction{ID: "sc:" + sc.ID, Name: sc.Name, Glyph: sc.Glyph, Color: sc.Color})
		}
	}
	return out
}

func titleCase(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if unicode.IsLetter(r) {
			if start {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
			start = false
		} else {
			b.WriteRune(r)
			start = unicode.IsSpace(r) || r == '-' || r == '\''
		}
	}
	return b.String()
}

func sentenceCase(s string) string {
	var b strings.Builder
	start := true
	for _, r := range strings.ToLower(s) {
		if start && unicode.IsLetter(r) {
			r = unicode.ToUpper(r)
			start = false
		}
		if r == '.' || r == '!' || r == '?' || r == '\n' {
			start = true
		}
		b.WriteRune(r)
	}
	return b.String()
}

func cleanSpaces(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	blank := false
	for _, l := range lines {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// transformSelection : nouveau texte pour les actions qui remplacent la sélection.
func transformSelection(id, s string) (string, bool) {
	switch id {
	case "upper":
		return strings.ToUpper(s), true
	case "lower":
		return strings.ToLower(s), true
	case "title":
		return titleCase(s), true
	case "sentence":
		return sentenceCase(s), true
	case "clean":
		return cleanSpaces(s), true
	case "plain":
		return s, true
	}
	return "", false
}

// runSelection exécute une action sur la sélection en cours.
func (a *App) runSelection(id, action string) (string, error) {
	sel, ok := pendingSelection(id)
	if !ok {
		return "", errors.New("sélection expirée : refaire le raccourci")
	}
	text := sel.Text
	if out, ok := transformSelection(action, text); ok {
		go func() {
			time.Sleep(150 * time.Millisecond) // le menu se ferme
			plat.FocusWindow(sel.Window)
			time.Sleep(120 * time.Millisecond)
			_ = pasteOver(out, true)
		}()
		return "", nil
	}
	q := url.QueryEscape(strings.TrimSpace(text))
	switch action {
	case "search":
		return "", plat.Open("https://www.google.com/search?q="+q, "")
	case "tr-fr":
		return "", plat.Open("https://translate.google.com/?sl=auto&tl=fr&op=translate&text="+q, "")
	case "tr-en":
		return "", plat.Open("https://translate.google.com/?sl=auto&tl=en&op=translate&text="+q, "")
	case "open":
		return "", plat.Open(strings.TrimSpace(text), "")
	case "count":
		words := len(strings.Fields(text))
		msg := pluralFR(words, "mot", "mots") + ", " + pluralFR(utf8.RuneCountInString(text), "caractère", "caractères")
		plat.Notify("Texte sélectionné", msg)
		return msg, nil
	case "phone":
		if a.outbox == nil {
			return "", errors.New("envoi indisponible")
		}
		it := a.outbox.AddText(text)
		a.notifyPhone([]OutItem{it}, true)
		plat.Notify(appName, "Envoyé au téléphone : rubrique « Reçu du PC ».")
		return "", nil
	case "qr":
		_, err := a.showQR("text", text, "", 0)
		return "", err
	}
	if strings.HasPrefix(action, "sc:") {
		sc, ok := a.store.Get(strings.TrimPrefix(action, "sc:"))
		if !ok {
			return "", errors.New("raccourci introuvable")
		}
		go func() {
			time.Sleep(150 * time.Millisecond)
			plat.FocusWindow(sel.Window)
			a.engine.Run(sc, text, "texte sélectionné")
		}()
		return "", nil
	}
	return "", errors.New("action inconnue")
}

func pluralFR(n int, one, many string) string {
	if n < 2 {
		return strconv.Itoa(n) + " " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (a *App) selectionRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/selection", func(w http.ResponseWriter, r *http.Request) {
		sel, ok := pendingSelection("")
		if !ok {
			writeJSON(w, 200, map[string]any{"active": false})
			return
		}
		// Une sélection ne sert qu'une fois : le prochain affichage du lanceur est normal.
		fresh := time.Since(sel.At) < 5*time.Second
		writeJSON(w, 200, map[string]any{"active": fresh, "id": sel.ID, "text": sel.Text, "actions": a.selActionsFor(sel.Text)})
	})
	api.HandleFunc("POST /api/selection/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		msg, err := a.runSelection(r.PathValue("id"), r.PathValue("action"))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"message": msg})
	})
}
