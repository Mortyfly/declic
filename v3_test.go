//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testPNG(t *testing.T) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	img.Set(2, 1, color.NRGBA{0, 0, 255, 0}) // transparent → blanc dans le DIB
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// fakeNtfy enregistre ce que reçoit un faux serveur ntfy.
type fakeNtfy struct {
	mu   sync.Mutex
	reqs []struct {
		Method, Path string
		Header       http.Header
		Body         []byte
	}
	status int
}

// snapshot : copie des requêtes reçues, à lire sans course avec le serveur.
func (f *fakeNtfy) snapshot() []struct {
	Method, Path string
	Header       http.Header
	Body         []byte
} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append(f.reqs[:0:0], f.reqs...)
}

func (f *fakeNtfy) start(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, struct {
			Method, Path string
			Header       http.Header
			Body         []byte
		}{r.Method, r.URL.Path, r.Header.Clone(), b})
		st := f.status
		f.mu.Unlock()
		if st != 0 {
			w.WriteHeader(st)
			_, _ = io.WriteString(w, `{"code":40001,"http":400,"error":"invalid request"}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"abc"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setupV3(t *testing.T) (*App, *otherPlatform, *fakeNtfy) {
	app, p := setup(t)
	app.outbox = NewOutbox(t.TempDir())
	app.engine.outbox = app.outbox
	app.engine.remoteURL = func() string { return "http://192.168.1.10:8787/r/tok" }
	f := &fakeNtfy{}
	srv := f.start(t)
	c := app.store.Config()
	c.NtfyServer = srv.URL
	c.NtfyTopic = "declic-test"
	_ = app.store.SetConfig(c)
	return app, p, f
}

func TestNtfyPublishAndErrors(t *testing.T) {
	app, _, f := setupV3(t)
	cfg := app.store.Config()
	if err := ntfyPublish(cfg, NtfyMsg{Title: "Été", Message: "Bonjour", Click: "https://x.fr"}); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal(f.snapshot()[0].Body, &body)
	if body["topic"] != "declic-test" || body["title"] != "Été" || body["click"] != "https://x.fr" || body["priority"] != float64(3) {
		t.Fatalf("%v", body)
	}
	f.status = 400
	err := ntfyPublish(cfg, NtfyMsg{Message: "x"})
	if err == nil || !strings.Contains(err.Error(), "invalid request") {
		t.Fatalf("erreur attendue lisible : %v", err)
	}
	cfg.NtfyTopic = ""
	if err := ntfyPublish(cfg, NtfyMsg{Message: "x"}); err == nil || !strings.Contains(err.Error(), "aucun sujet") {
		t.Fatal(err)
	}
	cfg.NtfyTopic = "mon sujet"
	if err := ntfyPublish(cfg, NtfyMsg{Message: "x"}); err == nil {
		t.Fatal("sujet avec espace accepté")
	}
	if tp := randomTopic(); !strings.HasPrefix(tp, "declic-") || len(tp) != 23 {
		t.Fatal(tp)
	}
}

func TestSendToPhone(t *testing.T) {
	app, p, f := setupV3(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "Facture été.pdf")
	_ = os.WriteFile(file, []byte("%PDF-1.4 test"), 0o644)

	// fichier : pièce jointe ntfy en PUT
	res, err := app.engine.sendToPhone("file", file+"\n", true)
	if err != nil || res != "Facture été.pdf" {
		t.Fatalf("%q %v", res, err)
	}
	r := (func() (r struct {
		Method, Path string
		Header       http.Header
		Body         []byte
	}) {
		l := f.snapshot()
		return l[len(l)-1]
	}())
	if r.Method != "PUT" || r.Path != "/declic-test" || string(r.Body) != "%PDF-1.4 test" {
		t.Fatalf("%s %s %q", r.Method, r.Path, r.Body)
	}
	if fn, _ := new(mime.WordDecoder).DecodeHeader(r.Header.Get("Filename")); fn != "Facture été.pdf" {
		t.Fatalf("Filename %q", r.Header.Get("Filename"))
	}
	// texte avec lien : click
	if _, err := app.engine.sendToPhone("text", "https://exemple.fr/page", true); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	_ = json.Unmarshal((func() (r struct {
		Method, Path string
		Header       http.Header
		Body         []byte
	}) {
		l := f.snapshot()
		return l[len(l)-1]
	}()).Body, &body)
	if body["click"] != "https://exemple.fr/page" {
		t.Fatalf("%v", body)
	}
	// presse-papier image
	p.mu.Lock()
	p.clipboard, p.Image = "", testPNG(t)
	p.mu.Unlock()
	res, err = app.engine.sendToPhone("clipboard", "", false)
	if err != nil || !strings.HasSuffix(res, ".png") {
		t.Fatalf("%q %v", res, err)
	}
	// erreurs
	if _, err := app.engine.sendToPhone("file", filepath.Join(dir, "absent.txt"), false); err == nil {
		t.Fatal("fichier absent accepté")
	}
	if _, err := app.engine.sendToPhone("file", dir, false); err == nil || !strings.Contains(err.Error(), "dossiers") {
		t.Fatal(err)
	}
	// ntfy en échec : déposé quand même
	f.status = 400
	res, err = app.engine.sendToPhone("text", "salut", true)
	if res == "" || err != nil {
		t.Fatalf("%q %v", res, err)
	}
	warned := false
	for _, e := range p.EventsCopy() {
		if strings.Contains(e, "Notification téléphone impossible") && strings.Contains(e, "invalid request") {
			warned = true
		}
	}
	if !warned {
		t.Fatal("pas d'avertissement sur le PC")
	}
	if n := len(app.outbox.List()); n != 4 {
		t.Fatalf("%d éléments dans la boîte d'envoi", n)
	}
	// fichier original intact
	if _, err := os.Stat(file); err != nil {
		t.Fatal("original supprimé")
	}
}

func TestOutboxServeAndPrune(t *testing.T) {
	o := NewOutbox(t.TempDir())
	a, _ := o.AddBytes("photo.png", []byte("img"))
	o.AddText("bonjour")
	rr := httptest.NewRecorder()
	o.Serve(rr, httptest.NewRequest("GET", "/x", nil), "latest")
	if rr.Body.String() != "img" || rr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%q %s", rr.Body, rr.Header())
	}
	rr = httptest.NewRecorder()
	o.Serve(rr, httptest.NewRequest("GET", "/x?download=1", nil), a.ID)
	if !strings.HasPrefix(rr.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(rr.Header())
	}
	for i := 0; i < outboxMaxItems+5; i++ {
		o.AddText("x")
	}
	if n := len(o.List()); n != outboxMaxItems {
		t.Fatalf("%d", n)
	}
	if _, err := os.Stat(filepath.Join(o.dir, a.ID)); !os.IsNotExist(err) {
		t.Fatal("ancien fichier non nettoyé")
	}
	o2 := NewOutbox(filepath.Dir(o.dir))
	if len(o2.List()) != outboxMaxItems {
		t.Fatal("index non sauvegardé")
	}
}

func TestBridgeImageClipboard(t *testing.T) {
	app, p, _ := setupV3(t)
	h := app.bridge.routes()
	tok := app.store.Config().Token
	img := testPNG(t)

	// iPhone → PC : corps « Fichier » sans type précis
	rr := bridgeReq(t, h, "POST", "/api/clipboard", tok, "application/octet-stream", bytes.NewReader(img))
	if rr.Code != 200 || p.Image == nil {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	// JPEG → converti en PNG
	var jb bytes.Buffer
	_ = jpeg.Encode(&jb, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil)
	rr = bridgeReq(t, h, "POST", "/api/clipboard", tok, "image/jpeg", &jb)
	if rr.Code != 200 || !bytes.HasPrefix(p.Image, []byte("\x89PNG")) {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	// HEIC : message clair
	rr = bridgeReq(t, h, "POST", "/api/clipboard", tok, "image/heic", strings.NewReader("\x00\x00\x00\x18ftypheic...."))
	if rr.Code != 400 || !strings.Contains(rr.Body.String(), "JPEG") {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	// texte en corps « Fichier »
	rr = bridgeReq(t, h, "POST", "/api/clipboard", tok, "text/plain", strings.NewReader("texte é"))
	if got, _ := p.ClipboardGet(); got != "texte é" || p.Image != nil {
		t.Fatalf("%q", got)
	}
	// multipart avec image
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "capture.png")
	_, _ = fw.Write(img)
	_ = mw.Close()
	rr = bridgeReq(t, h, "POST", "/api/clipboard", tok, mw.FormDataContentType(), &buf)
	if rr.Code != 200 || p.Image == nil {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	// PC → iPhone : pas de texte → image
	rr = bridgeReq(t, h, "GET", "/api/clipboard", tok, "", nil)
	if rr.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%s", rr.Header())
	}
	_ = p.ClipboardSet("du texte")
	rr = bridgeReq(t, h, "GET", "/api/clipboard", tok, "", nil)
	if rr.Body.String() != "du texte" {
		t.Fatalf("%q", rr.Body)
	}
	// boîte d'envoi via le pont
	app.outbox.AddText("coucou")
	rr = bridgeReq(t, h, "GET", "/api/outbox", tok, "", nil)
	var list []OutItem
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	if len(list) != 1 || list[0].Text != "coucou" {
		t.Fatalf("%s", rr.Body)
	}
	if rr := bridgeReq(t, h, "GET", "/api/outbox/"+list[0].ID+"?t="+tok, "", "", nil); rr.Body.String() != "coucou" {
		t.Fatalf("%s", rr.Body)
	}
}

func TestImageToDIB(t *testing.T) {
	img, _, err := decodeImage(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	dib := imageToDIB(img)
	back, err := dibToPNG(dib)
	if err != nil {
		t.Fatal(err)
	}
	got, _, _ := decodeImage(back)
	r, g, b, _ := got.At(0, 0).RGBA()
	if r>>8 != 255 || g != 0 || b != 0 {
		t.Fatal("rouge perdu")
	}
	r, g, b, _ = got.At(2, 1).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Fatal("transparence non aplatie en blanc")
	}
}

func TestMultiKillAndWait(t *testing.T) {
	app, p := setup(t)
	r := app.engine.Run(&Shortcut{ID: "k", Name: "K", Actions: []Action{
		act("kill", "process", "chrome, discord ;  spotify"),
		act("text", "text", "0.01"),
		act("wait", "seconds", "{{résultat}}", "unit", "min"),
	}}, "", "test")
	if !r.OK {
		t.Fatal(r.Error)
	}
	n := 0
	for _, e := range p.EventsCopy() {
		if strings.HasPrefix(e, "fermer ") {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("%d fermetures", n)
	}
	if r.DurationMs < 500 {
		t.Fatalf("attente trop courte : %d ms", r.DurationMs)
	}
}
