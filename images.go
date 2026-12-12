package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// ---------------------------------------------------------------------------
// Images perso des touches (PNG, JPEG, GIF animé, WebP), rangées dans le
// dossier de données sous un nom tiré de leur contenu.

const maxImage = 3 << 20

var imageIDPattern = regexp.MustCompile(`^[0-9a-f]{20}\.(png|jpg|gif|webp)$`)

func validImageID(id string) bool { return id == "" || imageIDPattern.MatchString(id) }

func imagesDir() string { return filepath.Join(dataDir(), "images") }

func imageExt(b []byte) string {
	switch http.DetectContentType(b) {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/gif":
		return "gif"
	case "image/webp":
		return "webp"
	}
	return ""
}

// hImageUpload : POST /api/images (corps : l'image).
func hImageUpload(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, maxImage+1))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if len(b) > maxImage {
		writeErr(w, 400, T("image trop lourde (3 Mo au plus)"))
		return
	}
	ext := imageExt(b)
	if ext == "" {
		writeErr(w, 400, T("format d'image non pris en charge : PNG, JPEG, GIF ou WebP"))
		return
	}
	id, err := storeImage(b, ext)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"id": id})
}

// storeImage range une image sous un nom tiré de son contenu.
func storeImage(b []byte, ext string) (string, error) {
	sum := sha256.Sum256(b)
	id := hex.EncodeToString(sum[:10]) + "." + ext
	if err := os.MkdirAll(imagesDir(), 0o755); err != nil {
		return "", err
	}
	return id, writeFileAtomic(filepath.Join(imagesDir(), id), b)
}

// hImage : GET /api/images/{id}.
func hImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" || !validImageID(id) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // le nom change avec le contenu
	http.ServeFile(w, r, filepath.Join(imagesDir(), id))
}

// shortcutImages : les images utilisées par ces raccourcis (pour un .declic).
func shortcutImages(list []*Shortcut) map[string][]byte {
	out := map[string][]byte{}
	total := 0
	add := func(id string) {
		if id == "" || out[id] != nil {
			return
		}
		b, err := os.ReadFile(filepath.Join(imagesDir(), id))
		if err != nil || total+len(b) > 20<<20 {
			return
		}
		total += len(b)
		out[id] = b
	}
	for _, sc := range list {
		add(sc.Image)
		if sc.States != nil {
			for _, st := range sc.States.States {
				add(st.Image)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// saveSharedImages range les images d'un .declic, seulement si leur nom
// correspond bien à leur contenu.
func saveSharedImages(m map[string][]byte) {
	for id, b := range m {
		if !imageIDPattern.MatchString(id) || len(b) > maxImage {
			continue
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:10])+"."+imageExt(b) != id {
			continue
		}
		p := filepath.Join(imagesDir(), id)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, b) {
			continue
		}
		_ = os.MkdirAll(imagesDir(), 0o755)
		_ = writeFileAtomic(p, b)
	}
}
