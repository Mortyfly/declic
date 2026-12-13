package main

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Outbox : ce que le PC envoie à l'iPhone. Les fichiers sont des copies
// gardées par Declic (jamais les originaux), effacées au bout d'une semaine.
type OutItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // file, text
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mime string `json:"mime"`
	At   int64  `json:"at"`
	Text string `json:"text,omitempty"`
}

type Outbox struct {
	mu    sync.Mutex
	dir   string
	items []OutItem
	mtime time.Time // date de index.json au dernier passage
}

const (
	outboxMaxItems = 50
	outboxMaxAge   = 7 * 24 * time.Hour
	outboxMaxBytes = 2 << 30
	outboxMaxFile  = 4 << 30
)

func NewOutbox(dataDir string) *Outbox {
	o := &Outbox{dir: filepath.Join(dataDir, "envois")}
	_ = os.MkdirAll(o.dir, 0o700)
	o.mu.Lock()
	o.syncLocked()
	o.recoverLocked()
	o.pruneLocked()
	o.mu.Unlock()
	return o
}

func (o *Outbox) index() string { return filepath.Join(o.dir, "index.json") }

// syncLocked relit l'index s'il a changé sur le disque (un autre processus
// Declic a pu y écrire) et fusionne : aucun envoi n'est perdu.
func (o *Outbox) syncLocked() {
	st, err := os.Stat(o.index())
	if err != nil || st.ModTime().Equal(o.mtime) {
		return
	}
	b, err := os.ReadFile(o.index())
	if err != nil {
		return
	}
	var disk []OutItem
	if json.Unmarshal(b, &disk) != nil {
		return
	}
	o.mtime = st.ModTime()
	seen := map[string]bool{}
	for _, it := range o.items {
		seen[it.ID] = true
	}
	for _, it := range disk {
		if !seen[it.ID] {
			o.items = append(o.items, it)
		}
	}
	// Un fichier effacé ailleurs ne revient pas.
	kept := o.items[:0]
	for _, it := range o.items {
		if it.Kind == "file" {
			if _, err := os.Stat(filepath.Join(o.dir, it.ID)); err != nil {
				continue
			}
		}
		kept = append(kept, it)
	}
	o.items = kept
	sort.SliceStable(o.items, func(i, j int) bool { return o.items[i].At > o.items[j].At })
}

// recoverLocked remet dans la liste les fichiers encore présents mais
// absents de l'index (index abîmé ou écrasé).
func (o *Outbox) recoverLocked() {
	known := map[string]bool{}
	for _, it := range o.items {
		known[it.ID] = true
	}
	entries, _ := os.ReadDir(o.dir)
	added := 0
	for _, e := range entries {
		if !e.IsDir() || known[e.Name()] {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(o.dir, e.Name()))
		if len(files) != 1 || files[0].IsDir() {
			continue
		}
		info, err := files[0].Info()
		if err != nil {
			continue
		}
		o.items = append(o.items, OutItem{ID: e.Name(), Kind: "file", Name: info.Name(), Size: info.Size(), Mime: mimeFor(info.Name()), At: info.ModTime().UnixMilli()})
		added++
	}
	if added > 0 {
		sort.SliceStable(o.items, func(i, j int) bool { return o.items[i].At > o.items[j].At })
		logf("envois vers le téléphone : %d fichier(s) retrouvé(s) hors de l'index", added)
	}
}

func (o *Outbox) saveLocked() {
	b, _ := json.Marshal(o.items)
	_ = writeFileAtomic(o.index(), b)
	if st, err := os.Stat(o.index()); err == nil {
		o.mtime = st.ModTime()
	}
}

// Clear efface tous les envois.
func (o *Outbox) Clear() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.syncLocked()
	n := len(o.items)
	for _, it := range o.items {
		_ = os.RemoveAll(filepath.Join(o.dir, it.ID))
	}
	o.items = []OutItem{}
	o.saveLocked()
	return n
}

func (o *Outbox) pruneLocked() {
	cut := time.Now().Add(-outboxMaxAge).UnixMilli()
	var total int64
	kept := []OutItem{}
	for i, it := range o.items { // le plus récent en premier
		total += it.Size
		if i >= outboxMaxItems || it.At < cut || (i > 0 && total > outboxMaxBytes) {
			_ = os.RemoveAll(filepath.Join(o.dir, it.ID))
			continue
		}
		kept = append(kept, it)
	}
	o.items = kept
	o.saveLocked()
}

func mimeFor(name string) string {
	if m := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); m != "" {
		return m
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".heic":
		return "image/heic"
	case ".mov":
		return "video/quicktime"
	}
	return "application/octet-stream"
}

func (o *Outbox) add(it OutItem) OutItem {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.syncLocked()
	o.items = append([]OutItem{it}, o.items...)
	o.pruneLocked()
	return it
}

// AddReader copie un flux dans la boîte d'envoi.
func (o *Outbox) AddReader(name string, r io.Reader) (OutItem, error) {
	name = sanitizeFilename(name)
	id := newID()
	d := filepath.Join(o.dir, id)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return OutItem{}, err
	}
	f, err := os.Create(filepath.Join(d, name))
	if err != nil {
		return OutItem{}, err
	}
	n, err := io.Copy(f, io.LimitReader(r, outboxMaxFile+1))
	cerr := f.Close()
	if err == nil && n > outboxMaxFile {
		err = errors.New("fichier trop gros (4 Go maximum)")
	}
	if err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.RemoveAll(d)
		return OutItem{}, err
	}
	return o.add(OutItem{ID: id, Kind: "file", Name: name, Size: n, Mime: mimeFor(name), At: time.Now().UnixMilli()}), nil
}

func (o *Outbox) AddFile(path string) (OutItem, error) {
	st, err := os.Stat(path)
	if err != nil {
		return OutItem{}, errors.New("fichier introuvable : " + path)
	}
	if st.IsDir() {
		return OutItem{}, errors.New("les dossiers ne peuvent pas être envoyés (le compresser d'abord) : " + filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return OutItem{}, err
	}
	defer f.Close()
	return o.AddReader(filepath.Base(path), f)
}

func (o *Outbox) AddBytes(name string, b []byte) (OutItem, error) {
	return o.AddReader(name, strings.NewReader(string(b)))
}

func (o *Outbox) AddText(text string) OutItem {
	return o.add(OutItem{ID: newID(), Kind: "text", Name: preview(text, 60), Size: int64(len(text)), Mime: "text/plain", At: time.Now().UnixMilli(), Text: text})
}

func (o *Outbox) List() []OutItem {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.syncLocked()
	out := make([]OutItem, len(o.items))
	copy(out, o.items)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

func (o *Outbox) Get(id string) (OutItem, string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, it := range o.items {
		if it.ID == id || (id == "latest" && it.Kind == "file") {
			if it.Kind == "text" {
				return it, "", true
			}
			return it, filepath.Join(o.dir, it.ID, it.Name), true
		}
	}
	return OutItem{}, "", false
}

func (o *Outbox) Delete(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.syncLocked()
	for i, it := range o.items {
		if it.ID == id {
			_ = os.RemoveAll(filepath.Join(o.dir, it.ID))
			o.items = append(o.items[:i], o.items[i+1:]...)
			o.saveLocked()
			return
		}
	}
}

// Serve envoie un élément au téléphone (fichier ou texte).
func (o *Outbox) Serve(w http.ResponseWriter, r *http.Request, id string) {
	it, path, ok := o.Get(id)
	if !ok {
		http.Error(w, "Rien à récupérer : il faut d'abord envoyer quelque chose depuis le PC.", http.StatusNotFound)
		return
	}
	if it.Kind == "text" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, it.Text)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "fichier expiré", http.StatusGone)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", it.Mime)
	// Une page web ou un SVG envoyé ne doit jamais s'exécuter sur l'adresse du
	// pont : téléchargement forcé et bac à sable. Photos, vidéos, PDF, documents
	// Office s'affichent normalement (l'iPhone les ouvre avec son aperçu, d'où
	// « Enregistrer » ou « Partager »).
	w.Header().Set("X-Content-Type-Options", "nosniff")
	disp := "inline"
	if !safeInline(it.Mime) {
		disp = "attachment"
		w.Header().Set("Content-Security-Policy", "sandbox")
	} else if r.URL.Query().Get("download") == "1" {
		disp = "attachment"
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": it.Name}))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", time.UnixMilli(it.At), f)
}

func safeInline(m string) bool {
	switch {
	case m == "image/svg+xml":
		return false
	case strings.HasPrefix(m, "image/"), strings.HasPrefix(m, "video/"), strings.HasPrefix(m, "audio/"),
		m == "application/pdf", strings.HasPrefix(m, "text/plain"), strings.HasPrefix(m, "text/csv"),
		strings.HasPrefix(m, "application/vnd.openxmlformats-officedocument."), m == "application/msword",
		m == "application/vnd.ms-excel", m == "application/vnd.ms-powerpoint", m == "application/rtf",
		m == "application/zip", m == "application/x-zip-compressed":
		return true
	}
	return false
}
