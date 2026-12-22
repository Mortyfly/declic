package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Annuler un raccourci : pendant qu'il tourne, chaque étape qui sait revenir
// en arrière note comment. Gardé en mémoire pour les dix derniers lancements.
// Rien n'est effacé en annulant : un fichier créé part à la Corbeille, un
// fichier modifié depuis n'est pas touché.

type undoOp struct {
	label string
	back  func() error
}

type undoLog struct {
	mu   sync.Mutex
	ops  []undoOp
	kept []string // étapes qui ne s'annulent pas (message envoyé, touche tapée…)
}

func (u *undoLog) add(label string, back func() error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.ops) < 500 {
		u.ops = append(u.ops, undoOp{label, back})
	}
}

func (u *undoLog) keep(name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, k := range u.kept {
		if k == name {
			return
		}
	}
	u.kept = append(u.kept, name)
}

type undoEntry struct {
	runID      int64
	shortcutID string
	name       string
	at         time.Time
	log        *undoLog
}

// UndoInfo : ce qu'annuler ferait, pour l'interface.
type UndoInfo struct {
	RunID      int64    `json:"runId"`
	ShortcutID string   `json:"shortcutId"`
	Name       string   `json:"name"`
	At         int64    `json:"at"`
	Changes    []string `json:"changes"`
	Kept       []string `json:"kept,omitempty"`
}

const maxUndo = 10

func (e *Engine) pushUndo(id int64, sc *Shortcut, u *undoLog) {
	if u == nil || len(u.ops) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.undos = append(e.undos, undoEntry{id, sc.ID, sc.Name, time.Now(), u})
	if len(e.undos) > maxUndo {
		e.undos = append([]undoEntry{}, e.undos[len(e.undos)-maxUndo:]...)
	}
}

// Undos : les lancements annulables, le plus récent d'abord.
func (e *Engine) Undos() []UndoInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []UndoInfo{}
	for i := len(e.undos) - 1; i >= 0; i-- {
		x := e.undos[i]
		info := UndoInfo{RunID: x.runID, ShortcutID: x.shortcutID, Name: x.name, At: x.at.UnixMilli(), Kept: x.log.kept}
		for _, o := range x.log.ops {
			info.Changes = append(info.Changes, o.label)
		}
		out = append(out, info)
	}
	return out
}

// Undo annule un lancement (0 = le dernier), de la dernière étape à la première.
func (e *Engine) Undo(id int64) (name string, done int, err error) {
	e.mu.Lock()
	i := len(e.undos) - 1
	for ; i >= 0 && id != 0 && e.undos[i].runID != id; i-- {
	}
	if i < 0 {
		e.mu.Unlock()
		return "", 0, errors.New(T("rien à annuler"))
	}
	x := e.undos[i]
	e.undos = append(e.undos[:i:i], e.undos[i+1:]...)
	e.mu.Unlock()
	var fails []string
	for j := len(x.log.ops) - 1; j >= 0; j-- {
		o := x.log.ops[j]
		if err := o.back(); err != nil {
			fails = append(fails, o.label+" : "+T(err.Error()))
			continue
		}
		done++
	}
	logf("annulation de « %s » : %d changement(s), %d impossible(s)", x.name, done, len(fails))
	if len(fails) > 0 {
		err = errors.New(strings.Join(fails, "\n"))
	}
	return x.name, done, err
}

var errChanged = errors.New("modifié depuis, laissé tel quel")

// undoTrash : un fichier créé par le raccourci part à la Corbeille.
func undoTrash(p string) (func() error, bool) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, false
	}
	size, mod := st.Size(), st.ModTime()
	return func() error {
		now, err := os.Stat(p)
		if err != nil {
			return nil // déjà parti
		}
		if !st.IsDir() && (now.Size() != size || !now.ModTime().Equal(mod)) {
			return errChanged
		}
		return plat.Trash([]string{p})
	}, true
}

// undoMove remet un fichier déplacé ou renommé à sa place.
func undoMove(from, to string) func() error {
	return func() error {
		if _, err := os.Stat(to); err != nil {
			return errors.New(T("le fichier n'est plus là"))
		}
		if _, err := os.Stat(from); err == nil {
			return errors.New(T("un autre fichier a pris sa place"))
		}
		if err := os.MkdirAll(filepath.Dir(from), 0o755); err != nil {
			return err
		}
		if err := os.Rename(to, from); err == nil {
			return nil
		}
		// Autre disque : copie complète d'abord, l'original part à la Corbeille.
		st, err := os.Stat(to)
		if err != nil {
			return err
		}
		if st.IsDir() {
			err = copyTree(to, from)
		} else {
			err = copyFile(to, from)
		}
		if err != nil {
			return err
		}
		return plat.Trash([]string{to})
	}
}

// undoNeutral : étapes sans effet durable, à ne pas citer parmi « ne s'annule pas ».
var undoNeutral = map[string]bool{
	"wait": true, "wait_for": true, "ask": true, "choose": true, "confirm": true, "choose_file": true, "ask_filename": true, "ask_iphone": true,
	"alert": true, "notify": true, "speak": true, "play_sound": true, "ocr": true, "qr_read": true, "qr_show": true, "net_check": true, "weather": true, "reveal": true,
	"pdf_text": true, "stop_shortcut": true, "clipboard_files": true, "state_set": true, "basket": true,
}

// undoMakes : étapes dont le résultat est la liste des fichiers qu'elles créent.
var undoMakes = map[string]bool{
	"zip": true, "image_resize": true, "image_convert": true, "image_rotate": true, "image_blur": true, "screenshot": true, "screen_record": true, "download": true,
	"pdf_from_images": true, "pdf_merge": true, "pdf_split": true, "pdf_compress": true, "pdf_pages": true, "pdf_rotate": true, "pdf_protect": true,
	"pdf_watermark": true, "pdf_to_images": true, "office_to_pdf": true, "text_to_docx": true, "table_convert": true,
}

// prepareUndo note l'état d'avant ; la fonction renvoyée est appelée après l'étape.
func (e *Engine) prepareUndo(a Action, def *ActionDef, rc *runCtx) func(out string, err error) {
	u := rc.undo
	if u == nil || dryReal[a.Type] || undoNeutral[a.Type] && a.Type != "clipboard_files" {
		return func(string, error) {}
	}
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	name := T(def.Name)
	files := func(out string, since time.Time, known map[string]bool) {
		for _, p := range pathList(out) {
			st, err := os.Stat(p)
			if err != nil || known[strings.ToLower(p)] || (!st.IsDir() && st.ModTime().Before(since.Add(-2*time.Second))) {
				continue
			}
			if back, ok := undoTrash(p); ok {
				u.add(strings.Replace(T("mettre « {} » à la Corbeille"), "{}", filepath.Base(p), 1), back)
			}
		}
	}
	switch a.Type {
	case "clipboard_set", "clipboard_set_files", "copy_image", "clipboard_files":
		return e.undoClipboard(u)
	case "volume":
		lvl, muted, err := plat.MasterVolume()
		if err != nil {
			break
		}
		return onOK(func(string) {
			u.add(fmt.Sprintf(T("volume à %d %%"), lvl), func() error {
				if err := plat.SetMasterVolume(lvl); err != nil {
					return err
				}
				return plat.SetAudioMuted(false, muted)
			})
		})
	case "app_volume":
		app := normProc(processNameOf(val("app")))
		list, _ := plat.AudioSessions()
		for _, s := range list {
			if normProc(s.Name) == app {
				s := s
				return onOK(func(string) {
					u.add(fmt.Sprintf(T("volume de %s à %d %%"), s.Name, s.Level), func() error {
						return plat.SetSessionVolume(s.Name, s.Level, map[bool]int{true: 1}[s.Muted])
					})
				})
			}
		}
	case "brightness":
		if v, err := plat.Brightness(); err == nil {
			return onOK(func(string) {
				u.add(fmt.Sprintf(T("luminosité à %d %%"), v), func() error { return plat.SetBrightness(v) })
			})
		}
	case "theme":
		if light, err := plat.ThemeLight(); err == nil {
			mode := map[bool]string{true: "light", false: "dark"}[light]
			return onOK(func(string) { u.add(T("thème de Windows d'avant"), func() error { return plat.SetTheme(mode) }) })
		}
	case "wallpaper":
		if p := plat.Wallpaper(); p != "" {
			return onOK(func(string) { u.add(T("fond d'écran d'avant"), func() error { return plat.SetWallpaper(p) }) })
		}
	case "audio_device":
		capture := strings.HasSuffix(raw("op"), "_in")
		list, _ := plat.AudioDevices(capture)
		for _, d := range list {
			if d.Default {
				d := d
				return onOK(func(string) {
					u.add(strings.Replace(T("son sur « {} »"), "{}", d.Name, 1), func() error { _, err := plat.SetAudioDevice(capture, d.Name); return err })
				})
			}
		}
	case "display_mode":
		if _, cur, err := plat.DisplayModes(); err == nil {
			return onOK(func(string) {
				u.add(fmt.Sprintf(T("écran en %d x %d, %d Hz"), cur.W, cur.H, cur.Hz), func() error { return plat.SetDisplayMode(cur.W, cur.H, cur.Hz) })
			})
		}
	case "mic":
		if m, err := plat.AudioMuted(true); err == nil {
			return onOK(func(string) { u.add(T("micro comme avant"), func() error { return plat.SetAudioMuted(true, m) }) })
		}
	case "wifi":
		if on, err := plat.WifiRadio(); err == nil {
			return onOK(func(string) { u.add(T("Wi-Fi comme avant"), func() error { return plat.SetWifiRadio(on) }) })
		}
	case "window", "window_place", "scene":
		if a.Type == "scene" {
			if raw("op") == "save" {
				return func(string, error) {}
			}
			if boolParam(a.Params, def, "sound") {
				if d, ok := defFor("volume"); ok {
					e.prepareUndo(Action{Type: "volume"}, d, rc)("", nil)
				}
			}
		}
		before := plat.WindowStates()
		return onOK(func(string) {
			if slices.EqualFunc(before, plat.WindowStates(), func(a, b WindowState) bool { a.Title, b.Title = "", ""; return a == b }) {
				return // rien n'a bougé (lire un titre, passer devant…)
			}
			u.add(T("fenêtres à leur place"), func() error { return restoreWindows(before) })
		})
	case "file_copy":
		src, move := pathList(val("paths")), raw("mode") == "move"
		return func(out string, _ error) { // même interrompue, ce qui est fait se défait
			for i, p := range pathList(out) {
				if move && i < len(src) {
					u.add(strings.Replace(T("remettre « {} » à sa place"), "{}", filepath.Base(src[i]), 1), undoMove(src[i], p))
				} else if back, ok := undoTrash(p); ok && !move {
					u.add(strings.Replace(T("mettre « {} » à la Corbeille"), "{}", filepath.Base(p), 1), back)
				}
			}
		}
	case "file_rename":
		from := cleanPath(val("path"))
		return onOK(func(out string) {
			if out != "" && out != from {
				u.add(strings.Replace(T("redonner son nom à « {} »"), "{}", filepath.Base(from), 1), undoMove(from, out))
			}
		})
	case "mkdir":
		p := cleanPath(val("path"))
		if _, err := os.Stat(p); err == nil {
			return func(string, error) {}
		}
		return onOK(func(string) {
			u.add(strings.Replace(T("retirer le dossier « {} » s'il est vide"), "{}", filepath.Base(p), 1), func() error {
				if os.Remove(p) != nil { // n'enlève qu'un dossier vide
					return errors.New(T("le dossier n'est pas vide"))
				}
				return nil
			})
		})
	case "unzip":
		start := time.Now()
		dest := cleanPath(val("dest"))
		_, err := os.Stat(dest)
		if dest == "" || err != nil { // dossier créé pour l'occasion
			return onOK(func(out string) { files(out, start, nil) })
		}
	case "file_append":
		p := cleanPath(val("path"))
		before, err := os.ReadFile(p)
		if err != nil && !errors.Is(err, os.ErrNotExist) || len(before) > 8<<20 {
			break
		}
		created := err != nil
		return onOK(func(string) {
			if created {
				if back, ok := undoTrash(p); ok {
					u.add(strings.Replace(T("mettre « {} » à la Corbeille"), "{}", filepath.Base(p), 1), back)
				}
				return
			}
			st, err := os.Stat(p)
			if err != nil {
				return
			}
			u.add(strings.Replace(T("contenu d'avant de « {} »"), "{}", filepath.Base(p), 1), func() error {
				now, err := os.Stat(p)
				if err != nil {
					return err
				}
				if now.Size() != st.Size() || !now.ModTime().Equal(st.ModTime()) {
					return errChanged
				}
				return writeFileAtomic(p, before)
			})
		})
	default:
		if undoMakes[a.Type] {
			start := time.Now()
			known := map[string]bool{} // un fichier déjà là (remplacé ou renvoyé tel quel) n'est pas jeté
			for _, v := range a.Params {
				for _, p := range pathList(rc.expand(v)) {
					if _, err := os.Stat(p); err == nil {
						known[strings.ToLower(p)] = true
					}
				}
			}
			clip := func(string, error) {}
			if a.Type == "screenshot" {
				clip = e.undoClipboard(u)
			}
			return func(out string, err error) { clip(out, err); files(out, start, known) }
		}
	}
	return func(_ string, err error) {
		if err == nil {
			u.keep(name)
		}
	}
}

func onOK(f func(out string)) func(string, error) {
	return func(out string, err error) {
		if err == nil {
			f(out)
		}
	}
}

func (e *Engine) undoClipboard(u *undoLog) func(string, error) {
	seq, secret := plat.ClipboardSeq(), plat.ClipboardSensitive()
	files, _ := plat.ClipboardFiles()
	text, _ := plat.ClipboardGet()
	var img []byte
	if text == "" && len(files) == 0 {
		img, _ = plat.ClipboardImagePNG()
	}
	return func(string, error) {
		after := plat.ClipboardSeq()
		if after == seq || secret || (text == "" && len(files) == 0 && img == nil) {
			return // inchangé, ou un mot de passe : jamais gardé
		}
		u.add(T("presse-papier d'avant"), func() error {
			if plat.ClipboardSeq() != after {
				return errChanged
			}
			switch {
			case len(files) > 0:
				return plat.ClipboardSetFiles(files)
			case text != "":
				return plat.ClipboardSet(text)
			}
			return plat.ClipboardSetImagePNG(img)
		})
	}
}

// restoreWindows remet les fenêtres encore ouvertes comme elles étaient.
func restoreWindows(before []WindowState) error {
	now := map[uintptr]WindowState{}
	for _, w := range plat.WindowStates() {
		now[w.Handle] = w
	}
	sort.SliceStable(before, func(i, j int) bool { return before[i].Show == "min" && before[j].Show != "min" })
	var last error
	for _, w := range before {
		cur, ok := now[w.Handle]
		if !ok || cur.X == w.X && cur.Y == w.Y && cur.W == w.W && cur.H == w.H && cur.Show == w.Show {
			continue
		}
		if err := plat.SetWindowState(w.Handle, w); err != nil {
			last = err
		}
	}
	return last
}

func (a *App) undoRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/undo", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.engine.Undos())
	})
	api.HandleFunc("POST /api/undo", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ RunID int64 }
		_ = readJSON(r, &body)
		name, n, err := a.engine.Undo(body.RunID)
		if err != nil && n == 0 {
			writeErr(w, 400, err.Error())
			return
		}
		res := map[string]any{"name": name, "undone": n}
		if err != nil {
			res["left"] = err.Error()
		}
		writeJSON(w, 200, res)
	})
}
