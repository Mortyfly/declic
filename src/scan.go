package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Scanner avec l'iPhone : la télécommande photographie les pages (redressées
// et nettoyées sur le téléphone), le PC en fait un PDF dans Documents › Scans.

const maxScanPages = 60

func (a *App) scanDir() string {
	return filepath.Join(plat.KnownFolder("documents"), "Scans")
}

func (b *Bridge) hScan(w http.ResponseWriter, r *http.Request) {
	mr, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "Envoi illisible.", 400)
		return
	}
	tmp, done := pdfTmpDir()
	defer done()
	var pages []string
	name, open := "", false
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, "Envoi interrompu : "+err.Error(), 400)
			return
		}
		switch part.FormName() {
		case "name":
			v, _ := io.ReadAll(io.LimitReader(part, 300))
			name = strings.TrimSpace(string(v))
		case "open":
			v, _ := io.ReadAll(io.LimitReader(part, 10))
			open = string(v) == "1"
		case "page":
			if len(pages) >= maxScanPages {
				http.Error(w, fmt.Sprintf("%d pages au plus.", maxScanPages), 400)
				return
			}
			p := filepath.Join(tmp, fmt.Sprintf("page-%03d.jpg", len(pages)+1))
			f, err := os.Create(p)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			n, err := io.Copy(f, io.LimitReader(part, 40<<20))
			f.Close()
			if err != nil || n == 0 {
				http.Error(w, "Page vide ou interrompue.", 400)
				return
			}
			pages = append(pages, p)
		}
	}
	out, err := b.app.makeScan(pages, name)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	b.event(r, "scan", filepath.Base(out))
	notify := b.app.store.Config().NotifyRemote
	if notify {
		plat.Notify("Scan reçu du téléphone", fmt.Sprintf("%s (%d page%s)", filepath.Base(out), len(pages), map[bool]string{true: "s"}[len(pages) > 1]))
	}
	if open {
		_ = plat.Open(out, "")
	}
	if b.app.auto != nil {
		b.app.auto.Fire("iphone_file", filepath.Base(out), out)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, filepath.Base(out))
}

func (a *App) makeScan(pages []string, name string) (string, error) {
	if len(pages) == 0 {
		return "", errors.New("aucune page reçue")
	}
	if name == "" {
		name = "Scan " + time.Now().Format("2006-01-02 15-04")
	}
	dir := a.scanDir()
	out := outPath(filepath.Join(dir, "x"), name, dir, ".pdf", "")
	if err := imagesToPDF(pages, out, "a4"); err != nil {
		_ = os.Remove(out)
		return "", fmt.Errorf("création du PDF impossible : %v", err)
	}
	logf("scan du téléphone : %s (%d pages)", out, len(pages))
	return out, nil
}
