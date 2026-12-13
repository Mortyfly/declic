//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (*App, *otherPlatform) {
	t.Helper()
	dir := t.TempDir()
	p := &otherPlatform{}
	plat = p
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := s.Config()
	c.ReceiveDir = filepath.Join(dir, "recus")
	c.NtfyTopic = "" // jamais de vrai réseau dans les tests
	_ = s.SetConfig(c)
	app := &App{store: s, engine: NewEngine(s), secret: "secret-de-test-123456"}
	app.outbox = NewOutbox(dir)
	app.engine.outbox = app.outbox
	app.bridge = &Bridge{app: app}
	return app, p
}

func act(typ string, kv ...string) Action {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return Action{Type: typ, Params: m}
}

func TestExamplesSeeded(t *testing.T) {
	app, _ := setup(t)
	list := app.store.List()
	if len(list) != 6 || list[0].Name != "Capture vers le téléphone" {
		t.Fatalf("exemples inattendus : %d", len(list))
	}
	for _, sc := range list {
		for _, a := range sc.Actions {
			if _, ok := catalogByType[a.Type]; !ok {
				t.Errorf("%s : action inconnue %s", sc.Name, a.Type)
			}
		}
		if _, ok := glyphCode(sc.Glyph); !ok {
			t.Errorf("%s : icône inconnue %s", sc.Name, sc.Glyph)
		}
	}
	// les exemples s'exécutent sans erreur
	for _, sc := range list {
		if r := app.engine.Run(sc, "", "test"); !r.OK {
			t.Errorf("%s : %s", sc.Name, r.Error)
		}
	}
}

func TestVariablesAndPipeline(t *testing.T) {
	app, p := setup(t)
	_ = p.ClipboardSet("Bonjour\nle monde,\nça va ?\n\nNouveau   paragraphe")
	sc := &Shortcut{ID: "x", Name: "Test", Actions: []Action{
		act("clipboard_get"),
		act("clean", "text", "{{Résultat}}", "mode", "lines"),
		act("text", "text", "[{{resultat}}] via {{ source }} {{inconnue}}", "saveAs", "Mon Texte"),
		act("case", "text", "{{mon texte}}", "mode", "upper"),
		act("clipboard_set"),
	}}
	r := app.engine.Run(sc, "", "test")
	if !r.OK {
		t.Fatal(r.Error)
	}
	want := "[BONJOUR LE MONDE, ÇA VA ?\n\nNOUVEAU PARAGRAPHE] VIA TEST {{INCONNUE}}"
	if r.Result != want {
		t.Fatalf("résultat %q", r.Result)
	}
	if got, _ := p.ClipboardGet(); got != want {
		t.Fatalf("presse-papier %q", got)
	}
}

func TestConditionStops(t *testing.T) {
	app, p := setup(t)
	sc := &Shortcut{ID: "c", Name: "Cond", Actions: []Action{
		act("text", "text", "abc"),
		act("condition", "op", "contains", "compare", "zzz"),
		act("notify", "title", "ne doit pas", "message", "apparaître"),
	}}
	r := app.engine.Run(sc, "", "test")
	if !r.OK || !r.Stopped {
		t.Fatalf("attendu arrêt propre : %+v", r)
	}
	for _, e := range p.EventsCopy() {
		if strings.Contains(e, "ne doit pas") {
			t.Fatal("notification exécutée malgré la condition")
		}
	}
}

func TestDisabledAndErrors(t *testing.T) {
	app, _ := setup(t)
	sc := &Shortcut{ID: "e", Name: "Err", Actions: []Action{
		{Type: "text", Params: map[string]string{"text": "x"}, Disabled: true},
		act("keys", "combo", "ctrl+machin"),
	}}
	r := app.engine.Run(sc, "", "test")
	if r.OK || !strings.Contains(r.Error, "étape 2") || !strings.Contains(r.Error, "machin") {
		t.Fatalf("erreur attendue : %+v", r)
	}
}

func TestRunCommandAndSubShortcut(t *testing.T) {
	app, _ := setup(t)
	child := &Shortcut{ID: "child", Name: "Enfant", Actions: []Action{
		act("run", "shell", "cmd", "script", "echo enfant-{{entrée}}"),
	}}
	_ = app.store.Put(child)
	sc := &Shortcut{ID: "p", Name: "Parent", Actions: []Action{
		act("text", "text", "42"),
		act("run_shortcut", "shortcut", "enfant"),
		act("replace", "find", "ENFANT", "with", "ok:", "ignorecase", "true"),
	}}
	r := app.engine.Run(sc, "", "test")
	if !r.OK || r.Result != "ok:-42" {
		t.Fatalf("%+v", r)
	}
}

func TestAskUsesRemoteInput(t *testing.T) {
	app, _ := setup(t)
	sc := &Shortcut{ID: "a", Name: "Ask", Actions: []Action{
		act("ask", "prompt", "Quoi ?"),
		act("text", "text", "reçu : {{résultat}}"),
	}}
	r := app.engine.Run(sc, "depuis iphone", "iPhone")
	if r.Result != "reçu : depuis iphone" {
		t.Fatalf("%q", r.Result)
	}
}

func TestTextOps(t *testing.T) {
	if got := cleanText("Une ligne cou-\npée ici\net là", "lines"); got != "Une ligne coupée ici et là" {
		t.Errorf("clean: %q", got)
	}
	if got := changeCase("bonjour l'équipe. ça va", "sentence"); got != "Bonjour l'équipe. Ça va" {
		t.Errorf("sentence: %q", got)
	}
	if got := changeCase("jean-pierre d'arc", "title"); got != "Jean-Pierre D'arc" {
		t.Errorf("title: %q", got)
	}
	if got := extractText("écris à a.b@ex.fr ou sur https://ex.fr/x, ou a.b@ex.fr", "emails"); got != "a.b@ex.fr" {
		t.Errorf("emails: %q", got)
	}
	if got := extractText("Appelle le 06 12 34 56 78 ou le 12", "phones"); got != "06 12 34 56 78" {
		t.Errorf("phones: %q", got)
	}
	if got, _ := replaceText("prix 10$", "10$", "20$", false, true); got != "prix 20$" {
		t.Errorf("replace: %q", got)
	}
}

func TestHotkeys(t *testing.T) {
	m, vk, err := parseHotkey("Ctrl+Alt+K")
	if err != nil || m != modCtrl|modAlt|modNoRepeat || vk != 'K' {
		t.Fatalf("%x %x %v", m, vk, err)
	}
	if _, vk, _ := parseHotkey("win+f13"); vk != 0x7C {
		t.Fatalf("f13 = %x", vk)
	}
	if _, _, err := parseHotkey("ctrl+shift"); err == nil {
		t.Fatal("erreur attendue")
	}
}

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		`..\..\Windows\evil.exe`: "evil.exe",
		`photo:1?.jpg`:           "photo_1_.jpg",
		`CON.txt`:                "_CON.txt",
		`nul.tar.gz`:             "_nul.tar.gz",
		`COM3.jpg`:               "_COM3.jpg",
		`Console.txt`:            "Console.txt",
		`  .  `:                  "fichier",
		"facture\u202Efdp.exe":   "facturefdp.exe",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}

// --- Pont iPhone -----------------------------------------------------------

func bridgeReq(t *testing.T, h http.Handler, method, path, token, ctype string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, body)
	req.RemoteAddr = "192.168.1.42:5555"
	if token != "" {
		req.Header.Set("X-Token", token)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestBridge(t *testing.T) {
	app, p := setup(t)
	h := app.bridge.routes()
	tok := app.store.Config().Token

	if rr := bridgeReq(t, h, "GET", "/api/ping", "", "", nil); rr.Code != 401 {
		t.Fatalf("sans jeton : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "GET", "/api/ping", "mauvais", "", nil); rr.Code != 401 {
		t.Fatalf("mauvais jeton : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "GET", "/api/ping?t="+tok, "", "", nil); rr.Code != 200 {
		t.Fatalf("jeton en paramètre : %d", rr.Code)
	}

	rr := bridgeReq(t, h, "GET", "/api/shortcuts", tok, "", nil)
	var list []map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	if len(list) != 3 {
		t.Fatalf("3 raccourcis iPhone attendus, %d : %s", len(list), rr.Body)
	}

	// Raccourci non autorisé depuis l'iPhone
	var gameID string
	for _, sc := range app.store.List() {
		if !sc.Remote {
			gameID = sc.ID
		}
	}
	if rr := bridgeReq(t, h, "POST", "/api/run/"+gameID, tok, "", nil); rr.Code != 404 {
		t.Fatalf("raccourci non distant exécuté : %d", rr.Code)
	}
	// Par nom, avec texte renvoyé
	echo := &Shortcut{ID: "echo", Name: "Écho", Remote: true, Actions: []Action{act("text", "text", "PC: {{entrée}}")}}
	_ = app.store.Put(echo)
	rr = bridgeReq(t, h, "POST", "/api/run/%C3%A9cho", tok, "application/json", strings.NewReader(`{"text":"salut"}`))
	if rr.Code != 200 || rr.Body.String() != "PC: salut" {
		t.Fatalf("run par nom : %d %q", rr.Code, rr.Body)
	}

	// Presse-papier aller-retour
	rr = bridgeReq(t, h, "POST", "/api/clipboard", tok, "text/plain", strings.NewReader("copié sur iPhone ✓"))
	if rr.Code != 200 {
		t.Fatal(rr.Body)
	}
	if got, _ := p.ClipboardGet(); got != "copié sur iPhone ✓" {
		t.Fatalf("presse-papier PC %q", got)
	}
	rr = bridgeReq(t, h, "GET", "/api/clipboard", tok, "", nil)
	if rr.Body.String() != "copié sur iPhone ✓" {
		t.Fatalf("lecture %q", rr.Body)
	}

	// Fichier brut avec nom
	recv := app.store.Config().ReceiveDir
	rr = bridgeReq(t, h, "POST", "/api/file?name=Facture%20mars.pdf", tok, "application/pdf", strings.NewReader("%PDF-test"))
	if rr.Code != 200 || rr.Body.String() != "Facture mars.pdf" {
		t.Fatalf("fichier brut : %d %q", rr.Code, rr.Body)
	}
	// Même nom → suffixe
	rr = bridgeReq(t, h, "POST", "/api/file?name=Facture%20mars.pdf", tok, "application/pdf", strings.NewReader("%PDF-2"))
	if rr.Body.String() != "Facture mars (2).pdf" {
		t.Fatalf("doublon : %q", rr.Body)
	}
	// Sans nom → extension déduite
	rr = bridgeReq(t, h, "POST", "/api/file", tok, "image/jpeg", strings.NewReader("jpeg"))
	if !strings.HasSuffix(rr.Body.String(), ".jpg") {
		t.Fatalf("sans nom : %q", rr.Body)
	}
	// Multipart (page web / Raccourcis en mode Formulaire)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "IMG_0001.HEIC")
	_, _ = fw.Write([]byte("heic"))
	fw, _ = mw.CreateFormFile("file", "../../evil.txt")
	_, _ = fw.Write([]byte("x"))
	_ = mw.Close()
	rr = bridgeReq(t, h, "POST", "/api/file", tok, mw.FormDataContentType(), &buf)
	if rr.Code != 200 || rr.Body.String() != "IMG_0001.HEIC\nevil.txt" {
		t.Fatalf("multipart : %d %q", rr.Code, rr.Body)
	}
	entries, _ := os.ReadDir(recv)
	if len(entries) != 5 {
		t.Fatalf("5 fichiers attendus dans %s, %d", recv, len(entries))
	}

	// Page télécommande
	if rr := bridgeReq(t, h, "GET", "/r/mauvais", "", "", nil); rr.Code != 403 {
		t.Fatalf("page avec mauvais jeton : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "GET", "/r/"+tok, "", "", nil); rr.Code != 200 || !strings.Contains(rr.Body.String(), tok) {
		t.Fatalf("page télécommande : %d", rr.Code)
	}
	if len(app.bridge.Events()) == 0 {
		t.Fatal("aucun événement journalisé")
	}
}
