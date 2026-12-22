package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Étapes qui regardent ou touchent l'écran : lire un QR code, filmer, flouter,
// cliquer sur un bouton par son nom. Et le bloc « Essayer / en cas d'échec ».

var catalogScreen = []ActionDef{
	{Type: "try", Name: "Essayer", Category: catLogic, Glyph: "flag",
		Description: "Essaie des étapes ; si l'une échoue, le raccourci passe à « En cas d'échec » au lieu de s'arrêter. Le message d'erreur est dans {{erreur}}."},
	{Type: "catch", Name: "En cas d'échec", Category: catHidden, Glyph: "flag"},
	{Type: "endtry", Name: "Fin de l'essai", Category: catHidden, Glyph: "flag"},

	{Type: "qr_read", Name: "Lire un QR code", Category: catImages, Glyph: "search",
		Description: "Lit le QR code affiché à l'écran, copié ou dans une image. Tout se fait sur ce PC. Plusieurs codes : un par ligne.",
		Produces:    true, Summary: "{source}",
		Fields: []Field{
			{Key: "source", Label: "Où", Kind: "select", Default: "screen", Options: opts("screen", "Tout l'écran", "zone", "Zone choisie à la souris", "clipboard", "Image du presse-papier", "file", "Fichier image")},
			{Key: "path", Label: "Image (si fichier)", Kind: "text", Template: true, Placeholder: "{{résultat}}", Pick: "file"},
			{Key: "open", Label: "Ouvrir l'adresse si c'en est une", Kind: "bool", Default: "false"},
		}},
	{Type: "screen_record", Name: "Filmer l'écran", Category: catImages, Glyph: "record",
		Description: "Enregistre l'écran en vidéo MP4 ou en GIF animé, sans le son. Le chemin du fichier devient le résultat. « Commencer » puis « Terminer » permettent de filmer pendant d'autres étapes.",
		Produces:    true, Summary: "{op} {format}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "timed", Options: opts("timed", "Filmer un temps donné", "start", "Commencer à filmer", "stop", "Terminer et enregistrer")},
			{Key: "format", Label: "Format", Kind: "select", Default: "mp4", Options: opts("mp4", "Vidéo MP4", "gif", "GIF animé")},
			{Key: "area", Label: "Quoi", Kind: "select", Default: "full", Options: opts("full", "Tout l'écran", "window", "La fenêtre active")},
			{Key: "seconds", Label: "Durée (secondes)", Kind: "text", Template: true, Default: "10", Help: "Pour « Filmer un temps donné ». Dix minutes au plus, une minute pour un GIF."},
			{Key: "folder", Label: "Dossier", Kind: "text", Template: true, Default: "{{vidéos}}\\Captures Declic"},
		}},
	{Type: "image_blur", Name: "Flouter une image", Category: catImages, Glyph: "edit",
		Description: "Masque une partie d'une image : ce qui semble privé (e-mails, numéros, adresses IP), des mots précis, une zone ou tout. L'original est gardé, la copie masquée devient le résultat.",
		Produces:    true, Summary: "{what}",
		Fields: []Field{
			{Key: "path", Label: "Image(s), une par ligne", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "what", Label: "Quoi masquer", Kind: "select", Default: "private", Options: opts("private", "Ce qui semble privé", "words", "Des mots précis", "zone", "Une zone", "all", "Toute l'image")},
			{Key: "how", Label: "Façon de masquer", Kind: "select", Default: "pixels", Options: opts("pixels", "Gros pixels", "black", "Rectangle noir"), Help: "Le rectangle noir est plus sûr pour un mot de passe ou un numéro de carte."},
			{Key: "words", Label: "Mots à masquer, séparés par des virgules", Kind: "text", Template: true},
			{Key: "zone", Label: "Zone (gauche, haut, largeur, hauteur en pixels)", Kind: "text", Template: true, Placeholder: "0, 0, 400, 80"},
		}},
	{Type: "click_button", Name: "Cliquer sur un bouton par son nom", Category: catApps, Glyph: "bolt",
		Description: "Trouve un bouton, un lien, un onglet ou une case dans une fenêtre d'après son texte, et l'actionne. Plus fiable qu'une position de souris : la fenêtre peut bouger ou changer de taille.",
		Produces:    true, Summary: "« {name} »",
		Fields: []Field{
			{Key: "name", Label: "Texte du bouton", Kind: "text", Template: true, Placeholder: "Enregistrer"},
			{Key: "process", Label: "Appli (vide = fenêtre active)", Kind: "text", Template: true, Pick: "process"},
			{Key: "wait", Label: "Attendre qu'il apparaisse (secondes)", Kind: "text", Template: true, Default: "5"},
		}},
}

func (e *Engine) execScreen(a Action, def *ActionDef, rc *runCtx) (string, bool, error) {
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	num := func(k string, d float64) float64 {
		if f, ok := parseNumber(val(k)); ok {
			return f
		}
		return d
	}
	switch a.Type {
	case "qr_read":
		img, err := e.sourceImage(rc, raw("source"), val("path"))
		if err != nil {
			return "", true, err
		}
		texts, err := decodeQR(img)
		if err != nil {
			return "", true, errors.New(T(err.Error()))
		}
		if boolParam(a.Params, def, "open") && (strings.HasPrefix(texts[0], "https://") || strings.HasPrefix(texts[0], "http://")) {
			err = plat.Open(texts[0], "")
		}
		return strings.Join(texts, "\n"), true, err
	case "screen_record":
		switch raw("op") {
		case "stop":
			p, err := recorder.stop()
			return p, true, err
		case "start":
			return "", true, recorder.start(raw("format"), raw("area"), recordDir(val("folder")))
		}
		sec := num("seconds", 10)
		if sec < 1 || sec > 600 || (sec > 60 && raw("format") == "gif") {
			return "", true, errors.New(T("durée à filmer : de 1 seconde à 10 minutes (1 minute pour un GIF)"))
		}
		if err := recorder.start(raw("format"), raw("area"), recordDir(val("folder"))); err != nil {
			return "", true, err
		}
		select {
		case <-time.After(time.Duration(sec * float64(time.Second))):
		case <-rc.ctx.Done(): // arrêté à la demande : ce qui est filmé est gardé
		}
		p, err := recorder.stop()
		if err == nil {
			err = rc.ctx.Err()
		}
		return p, true, err
	case "image_blur":
		paths := pathList(val("path"))
		if len(paths) == 0 {
			return "", true, errors.New("aucune image indiquée")
		}
		var out []string
		for _, p := range paths {
			dst, err := blurImage(p, raw("what"), raw("how"), val("words"), val("zone"))
			if err != nil {
				return strings.Join(out, "\n"), true, err
			}
			out = append(out, dst)
		}
		return strings.Join(out, "\n"), true, nil
	case "click_button":
		name := strings.TrimSpace(val("name"))
		if name == "" {
			return "", true, errors.New(T("texte du bouton à indiquer"))
		}
		wait := time.Duration(max(0, min(120, num("wait", 5))) * float64(time.Second))
		s, err := clickNamed(rc.ctx, processNameOf(val("process")), name, wait)
		return s, true, err
	}
	return "", false, nil
}

// clickNamed essaie jusqu'à ce que le bouton apparaisse.
func clickNamed(ctx context.Context, process, name string, wait time.Duration) (string, error) {
	deadline := time.Now().Add(wait)
	for {
		got, err := plat.ClickNamed(process, name)
		if err == nil {
			return got, nil
		}
		if !time.Now().Before(deadline) {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// sourceImage : l'image à lire (écran, zone, presse-papier ou fichier).
func (e *Engine) sourceImage(rc *runCtx, source, path string) (image.Image, error) {
	var b []byte
	var err error
	switch source {
	case "file":
		p := cleanPath(path)
		if p == "" {
			return nil, errors.New("aucun fichier image indiqué")
		}
		img, _, err := loadImage(p)
		return img, err
	case "clipboard":
		if fs, _ := plat.ClipboardFiles(); len(fs) > 0 && isImageFile(fs[0]) {
			img, _, err := loadImage(fs[0])
			return img, err
		}
		if b, err = plat.ClipboardImagePNG(); err == nil && b == nil {
			err = errors.New("le presse-papier ne contient pas d'image")
		}
	case "zone":
		b, err = captureZone(rc.ctx)
	default:
		b, err = plat.CaptureScreenPNG()
	}
	if err != nil {
		return nil, err
	}
	img, _, err := decodeImage(b)
	return img, err
}

// ------------------------------------------------------------ flouter

// OCRWord : un mot reconnu et son rectangle dans l'image.
type OCRWord struct {
	Line       int
	Text       string
	X, Y, W, H int
}

var privatePatterns = []*regexp.Regexp{
	regexp.MustCompile(`[\w.+-]+\s?@\s?[\w-]+(?:\s?\.\s?[\w-]+)+`),                      // e-mail
	regexp.MustCompile(`(?:\+\d{1,3}|\b0)\s?\(?\d?\)?(?:[\s.\-]?\d{2}){4}\b`),           // téléphone
	regexp.MustCompile(`\b\d{4}[\s-]?\d{4}[\s-]?\d{4}[\s-]?\d{1,4}\b`),                  // carte
	regexp.MustCompile(`\b[A-Z]{2}\d{2}(?:\s?[A-Z0-9]{4}){3,7}(?:\s?[A-Z0-9]{1,4})?\b`), // IBAN
	regexp.MustCompile(`\b[12]\s?\d{2}\s?\d{2}\s?\d{2}\s?\d{3}\s?\d{3}(?:\s?\d{2})?\b`), // sécurité sociale
	regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`),                                   // adresse IP
}

// wordsToMask : les rectangles à masquer, d'après le texte reconnu ligne par ligne.
func wordsToMask(words []OCRWord, want []string) []image.Rectangle {
	var out []image.Rectangle
	for i := 0; i < len(words); {
		j := i
		var line strings.Builder
		var starts []int
		for j < len(words) && words[j].Line == words[i].Line {
			if j > i {
				line.WriteByte(' ')
			}
			starts = append(starts, line.Len())
			line.WriteString(words[j].Text)
			j++
		}
		text := line.String()
		var spans [][]int
		if want == nil {
			for _, re := range privatePatterns {
				spans = append(spans, re.FindAllStringIndex(text, -1)...)
			}
		} else {
			for k := i; k < j; k++ { // mots précis : un mot qui le contient, sans accents ni majuscules
				for _, w := range want {
					if strings.Contains(fold(words[k].Text), w) {
						spans = append(spans, []int{starts[k-i], starts[k-i] + 1})
					}
				}
			}
			for _, w := range want { // expressions de plusieurs mots
				if !strings.Contains(w, " ") {
					continue
				}
				f := make([]string, 0, j-i)
				for k := i; k < j; k++ {
					f = append(f, fold(words[k].Text))
				}
				ws := strings.Fields(w)
				for k := 0; k+len(ws) <= len(f); k++ {
					if strings.Contains(strings.Join(f[k:k+len(ws)], " "), w) {
						spans = append(spans, []int{starts[k], starts[k+len(ws)-1] + 1})
					}
				}
			}
		}
		for _, s := range spans {
			for k := i; k < j; k++ {
				if a := starts[k-i]; a < s[1] && a+len(words[k].Text) > s[0] {
					w := words[k]
					pad := max(2, w.H/5)
					out = append(out, image.Rect(w.X-pad, w.Y-pad, w.X+w.W+pad, w.Y+w.H+pad))
				}
			}
		}
		i = j
	}
	return out
}

func blurImage(p, what, how, words, zone string) (string, error) {
	img, format, err := loadImage(p)
	if err != nil {
		return "", err
	}
	b := img.Bounds()
	var rects []image.Rectangle
	switch what {
	case "all":
		rects = []image.Rectangle{image.Rect(0, 0, b.Dx(), b.Dy())}
	case "zone":
		var n []int
		for _, s := range strings.FieldsFunc(zone, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == 'x' }) {
			if v, err := strconv.Atoi(s); err == nil {
				n = append(n, v)
			}
		}
		if len(n) != 4 || n[2] <= 0 || n[3] <= 0 {
			return "", errors.New(T("zone à indiquer : gauche, haut, largeur, hauteur (ex. 0, 0, 400, 80)"))
		}
		rects = []image.Rectangle{image.Rect(n[0], n[1], n[0]+n[2], n[1]+n[3])}
	default:
		var want []string
		if what == "words" {
			want = []string{}
			for _, w := range strings.FieldsFunc(words, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
				if w = strings.Join(strings.Fields(fold(w)), " "); w != "" {
					want = append(want, w)
				}
			}
			if len(want) == 0 {
				return "", errors.New(T("mots à masquer à indiquer"))
			}
		}
		found, err := plat.OCRWords(p)
		if err != nil {
			return "", err
		}
		// Rien trouvé : la copie est faite quand même, le raccourci poursuit.
		rects = wordsToMask(found, want)
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	for _, r := range rects {
		maskRect(dst, r, how == "black")
	}
	ext, target := ".png", "png"
	if format == "jpeg" {
		ext, target = filepath.Ext(p), "jpeg"
	}
	out := derivedPath(p, "masquée", ext)
	return out, saveImage(dst, out, target, 92)
}

// maskRect noircit le rectangle, ou le remplace par quelques gros pixels.
func maskRect(img *image.RGBA, r image.Rectangle, black bool) {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	cell := max(8, min(r.Dx(), r.Dy())/3)
	for y0 := r.Min.Y; y0 < r.Max.Y; y0 += cell {
		for x0 := r.Min.X; x0 < r.Max.X; x0 += cell {
			c := image.Rect(x0, y0, x0+cell, y0+cell).Intersect(r)
			var s [3]int
			n := c.Dx() * c.Dy()
			for y := c.Min.Y; y < c.Max.Y && !black; y++ {
				for x := c.Min.X; x < c.Max.X; x++ {
					i := img.PixOffset(x, y)
					s[0], s[1], s[2] = s[0]+int(img.Pix[i]), s[1]+int(img.Pix[i+1]), s[2]+int(img.Pix[i+2])
				}
			}
			for y := c.Min.Y; y < c.Max.Y; y++ {
				for x := c.Min.X; x < c.Max.X; x++ {
					i := img.PixOffset(x, y)
					img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(s[0]/n), uint8(s[1]/n), uint8(s[2]/n), 255
				}
			}
		}
	}
}

// ------------------------------------------------------------ filmer

// ScreenGrabber : images successives d'une partie de l'écran (BGRA, de haut en bas).
type ScreenGrabber interface {
	Size() (w, h int)
	Grab() ([]byte, error)
	Close()
}

// VideoWriter reçoit les images et écrit le fichier.
type VideoWriter interface {
	Frame(bgra []byte, at time.Duration) error
	Close() error
}

type screenRecorder struct {
	mu   sync.Mutex
	quit chan struct{}
	done chan error
	path string
}

var recorder = &screenRecorder{}

func recordDir(folder string) string {
	if d := cleanPath(folder); d != "" {
		return d
	}
	return brandDir(plat.KnownFolder("videos"), "Captures Declic")
}

func (r *screenRecorder) active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.quit != nil
}

func (r *screenRecorder) start(format, area, dir string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quit != nil {
		return errors.New(T("un enregistrement de l'écran est déjà en cours"))
	}
	x, y, w, h := 0, 0, 0, 0 // 0 × 0 : tout l'écran principal
	if area == "window" {
		var ok bool
		if x, y, w, h, ok = plat.ActiveWindowRect(); !ok {
			return errors.New(T("aucune fenêtre active"))
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ext, fps := ".mp4", 25
	if format == "gif" {
		ext, fps = ".gif", 10
	}
	path := uniquePath(dir, "Écran "+time.Now().Format("2006-01-02 15-04-05")+ext)
	quit, done, ready := make(chan struct{}), make(chan error, 1), make(chan error, 1)
	go recordLoop(x, y, w, h, fps, path, ext == ".gif", quit, done, ready)
	if err := <-ready; err != nil {
		return err
	}
	r.quit, r.done, r.path = quit, done, path
	return nil
}

// stop termine l'enregistrement et renvoie le fichier.
func (r *screenRecorder) stop() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.quit == nil {
		return "", errors.New(T("aucun enregistrement de l'écran en cours"))
	}
	close(r.quit)
	err := <-r.done
	p := r.path
	r.quit, r.done, r.path = nil, nil, ""
	if err != nil {
		return "", err
	}
	return p, nil
}

const maxRecord = 30 * time.Minute // « Commencer » sans « Terminer » ne remplit pas le disque

func recordLoop(x, y, w, h, fps int, path string, gifOut bool, quit chan struct{}, done, ready chan error) {
	unlock := plat.LockThread() // la capture et l'encodeur vivent sur un seul fil
	defer unlock()
	g, err := plat.ScreenGrabber(x, y, w, h)
	if err != nil {
		ready <- err
		return
	}
	defer g.Close()
	gw, gh := g.Size()
	var out VideoWriter
	limit := maxRecord
	if gifOut {
		limit = time.Minute
		out, err = newGIFWriter(path, gw, gh)
	} else {
		out, err = plat.VideoWriter(path, gw, gh, fps)
	}
	if err != nil {
		ready <- err
		return
	}
	ready <- nil
	start := time.Now()
	tick := time.NewTicker(time.Second / time.Duration(fps))
	defer tick.Stop()
	var ferr error
	for n := 0; ferr == nil && time.Since(start) < limit; n++ {
		var b []byte
		if b, ferr = g.Grab(); ferr == nil {
			ferr = out.Frame(b, time.Since(start))
		}
		select {
		case <-quit:
			goto end
		case <-tick.C:
		}
	}
end:
	cerr := out.Close()
	if ferr == nil {
		ferr = cerr
	}
	if ferr != nil {
		ferr = fmt.Errorf(T("enregistrement de l'écran impossible : %v"), ferr)
	}
	done <- ferr
}
