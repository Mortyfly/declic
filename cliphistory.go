package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type ClipEntry struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	At     int64  `json:"at"`
	Pinned bool   `json:"pinned,omitempty"`
}

// ClipHistory garde les derniers textes copiés (jamais ceux marqués
// confidentiels par les gestionnaires de mots de passe).
type ClipHistory struct {
	app     *App
	mu      sync.Mutex
	entries []ClipEntry
	lastSeq uint32
	path    string
	dirty   bool
}

const clipMaxChars = 100_000

func NewClipHistory(app *App) *ClipHistory {
	h := &ClipHistory{app: app, path: filepath.Join(app.store.dir, "clipboard.json")}
	if b, err := os.ReadFile(h.path); err == nil {
		_ = json.Unmarshal(b, &h.entries)
	}
	return h
}

func (h *ClipHistory) List() []ClipEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ClipEntry, len(h.entries))
	copy(out, h.entries)
	return out
}

func (h *ClipHistory) Add(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	if len(text) > clipMaxChars {
		text = text[:clipMaxChars]
		for !utf8.ValidString(text) { // ne pas couper un caractère accentué en deux
			text = text[:len(text)-1]
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	pinned := false
	for i, e := range h.entries {
		if e.Text == text {
			pinned = e.Pinned
			h.entries = append(h.entries[:i], h.entries[i+1:]...)
			break
		}
	}
	h.entries = append([]ClipEntry{{ID: newID(), Text: text, At: time.Now().UnixMilli(), Pinned: pinned}}, h.entries...)
	h.trimLocked()
	h.dirty = true
}

func (h *ClipHistory) trimLocked() {
	max := h.app.store.Config().ClipMax
	kept := h.entries[:0]
	n := 0
	for _, e := range h.entries {
		if e.Pinned || n < max {
			kept = append(kept, e)
			if !e.Pinned {
				n++
			}
		}
	}
	h.entries = kept
}

func (h *ClipHistory) Get(id string) (ClipEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.entries {
		if e.ID == id {
			return e, true
		}
	}
	return ClipEntry{}, false
}

func (h *ClipHistory) SetPinned(id string, pinned bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.entries {
		if h.entries[i].ID == id {
			h.entries[i].Pinned = pinned
			h.dirty = true
			return true
		}
	}
	return false
}

func (h *ClipHistory) Delete(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, e := range h.entries {
		if e.ID == id {
			h.entries = append(h.entries[:i], h.entries[i+1:]...)
			h.dirty = true
			return
		}
	}
}

// Clear efface tout sauf les éléments épinglés.
func (h *ClipHistory) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	kept := []ClipEntry{}
	for _, e := range h.entries {
		if e.Pinned {
			kept = append(kept, e)
		}
	}
	h.entries = kept
	h.dirty = true
}

func (h *ClipHistory) save() {
	h.mu.Lock()
	if !h.dirty {
		h.mu.Unlock()
		return
	}
	b, _ := json.Marshal(h.entries)
	h.dirty = false
	h.mu.Unlock()
	_ = writeFileAtomic(h.path, b)
}

// poll vérifie le presse-papier et enregistre les nouveaux textes.
func (h *ClipHistory) poll() {
	seq := plat.ClipboardSeq()
	if seq == h.lastSeq {
		return
	}
	h.lastSeq = seq
	if !h.app.store.Config().ClipOn() || plat.ClipboardSensitive() {
		return
	}
	if t, err := plat.ClipboardGet(); err == nil {
		h.Add(t)
	}
}

func (h *ClipHistory) Start() {
	h.lastSeq = plat.ClipboardSeq()
	go func() {
		tick := time.NewTicker(700 * time.Millisecond)
		save := time.NewTicker(5 * time.Second)
		for {
			select {
			case <-tick.C:
				h.poll()
			case <-save.C:
				h.save()
			}
		}
	}()
}
