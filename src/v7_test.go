//go:build !windows

package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQRCodes(t *testing.T) {
	app, p := setup(t)
	app.engine.showQR = app.showQR
	c := app.store.Config()
	c.BridgeEnabled = true
	_ = app.store.SetConfig(c)

	if r := run1(t, app, "", act("qr_show", "what", "text", "text", "https://exemple.fr/a")); !r.OK || r.Result != "https://exemple.fr/a" {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(strings.Join(p.EventsCopy(), "|"), "fenêtre http://127.0.0.1:") {
		t.Fatal("fenêtre non ouverte", p.EventsCopy())
	}
	if r := run1(t, app, "", act("qr_show", "what", "text", "text", "")); r.OK {
		t.Fatal("texte vide accepté")
	}
	p.SSID = "Box Maison"
	if r := run1(t, app, "", act("qr_show", "what", "wifi")); r.Result != `WIFI:T:WPA;S:Box Maison;P:motdepasse\;1;;` {
		t.Fatal(r.Result)
	}

	// Fichier : lien temporaire servi par le pont, sans jeton
	if len(lanAddresses()) == 0 {
		t.Skip("pas de réseau dans ce bac à sable")
	}
	dir := t.TempDir()
	f := filepath.Join(dir, "Facture été.pdf")
	_ = os.WriteFile(f, []byte("%PDF-1.4 test"), 0o644)
	r := run1(t, app, f, act("qr_show", "what", "file", "path", "{{entrée}}"))
	if !r.OK || !strings.Contains(r.Result, "/s/") || strings.Contains(r.Result, c.Token) {
		t.Fatalf("%+v", r)
	}
	path := r.Result[strings.Index(r.Result, "/s/"):]
	h := app.bridge.routes()
	rr := bridgeReq(t, h, "GET", path, "", "", nil)
	if rr.Code != 200 || rr.Body.String() != "%PDF-1.4 test" || !strings.HasPrefix(rr.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("%d %q %v", rr.Code, rr.Body.String(), rr.Header())
	}
	if rr := bridgeReq(t, h, "GET", "/s/inconnu/x.pdf", "", "", nil); rr.Code != 410 {
		t.Fatal(rr.Code)
	}
	// plusieurs fichiers : un zip ; expiration
	g := filepath.Join(dir, "b.txt")
	_ = os.WriteFile(g, []byte("b"), 0o644)
	r = run1(t, app, f+"\n"+g, act("qr_show", "what", "file", "path", "{{entrée}}", "minutes", "1"))
	if !strings.Contains(r.Result, ".zip") {
		t.Fatal(r.Result)
	}
	qrs.mu.Lock()
	for _, s := range qrs.shares {
		s.Expires = time.Now().Add(-time.Second)
	}
	qrs.mu.Unlock()
	if rr := bridgeReq(t, h, "GET", r.Result[strings.Index(r.Result, "/s/"):], "", "", nil); rr.Code != 410 {
		t.Fatal("lien expiré encore servi", rr.Code)
	}
}

func TestScanFromPhone(t *testing.T) {
	app, p := setup(t)
	docs := t.TempDir()
	p.Folders = map[string]string{"documents": docs}
	dir := t.TempDir()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "Bail signé")
	_ = mw.WriteField("open", "1")
	for i := 0; i < 3; i++ {
		pth := filepath.Join(dir, "p.jpg")
		writeJPEG(t, pth, 600, 800)
		b, _ := os.ReadFile(pth)
		w, _ := mw.CreateFormFile("page", "page.jpg")
		_, _ = w.Write(b)
	}
	_ = mw.Close()
	rr := bridgeReq(t, app.bridge.routes(), "POST", "/api/scan", app.store.Config().Token, mw.FormDataContentType(), &body)
	if rr.Code != 200 || rr.Body.String() != "Bail signé.pdf" {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	out := filepath.Join(docs, "Scans", "Bail signé.pdf")
	if n, err := pdfPageCount(out); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if !strings.Contains(strings.Join(p.EventsCopy(), "|"), "ouvrir") {
		t.Fatal("PDF non ouvert")
	}
	// sans nom : « Scan date heure »
	var b2 bytes.Buffer
	mw = multipart.NewWriter(&b2)
	w, _ := mw.CreateFormFile("page", "page.jpg")
	bb, _ := os.ReadFile(filepath.Join(dir, "p.jpg"))
	_, _ = w.Write(bb)
	_ = mw.Close()
	rr = bridgeReq(t, app.bridge.routes(), "POST", "/api/scan", app.store.Config().Token, mw.FormDataContentType(), &b2)
	if rr.Code != 200 || !strings.HasPrefix(rr.Body.String(), "Scan ") {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
}

// Clic droit puis « Demander » : la question est posée, le fichier cliqué
// reste dans {{entrée}} (bug « pages d:\… incompréhensibles »).
func TestAskNotAnsweredByClickedFile(t *testing.T) {
	app, p := setup(t)
	sc := &Shortcut{ID: "x", Name: "x", Actions: []Action{
		{Type: "ask", Params: map[string]string{"prompt": "Pages ?", "default": "2-3", "saveAs": "pages"}},
		act("text", "text", "{{pages}}|{{entrée}}"),
	}}
	r := app.engine.Run(sc, `D:\documents\rapport.pdf`, "menu clic droit")
	if r.Result != `2-3|D:\documents\rapport.pdf` || !strings.Contains(strings.Join(p.EventsCopy(), "|"), "question") {
		t.Fatalf("%+v", r)
	}
	// depuis l'iPhone, le texte envoyé répond toujours
	if r := app.engine.Run(sc, "1-4", "iPhone"); r.Result != "1-4|1-4" {
		t.Fatalf("%+v", r)
	}
}

// Changer le raccourci du mini-lanceur le réinscrit auprès de Windows.
func TestPaletteHotkeyChangeReregisters(t *testing.T) {
	app, p := setup(t)
	before := len(p.EventsCopy())
	rr := httptest.NewRecorder()
	app.hConfig(rr, httptest.NewRequest("PUT", "/api/config", strings.NewReader(`{"paletteKey":"ctrl+alt+k"}`)))
	if rr.Code != 200 || app.store.Config().PaletteHotkey() != "ctrl+alt+k" {
		t.Fatal(rr.Code, rr.Body)
	}
	if !strings.Contains(strings.Join(p.EventsCopy()[before:], "|"), "raccourcis") {
		t.Fatal("raccourcis non réinscrits", p.EventsCopy()[before:])
	}
}
