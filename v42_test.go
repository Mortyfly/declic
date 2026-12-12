//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRemoteInputAndPower(t *testing.T) {
	app, p := setup(t)
	var dictate Template
	for _, tp := range templates {
		if tp.Key == "dictate" {
			dictate = tp
		}
	}
	sc := dictate.Shortcut
	sc.ID, sc.Name = "dic", "Dicter"
	_ = app.store.Put(&sc)
	h := app.bridge.routes()
	tok := app.store.Config().Token
	rr := bridgeReq(t, h, "GET", "/api/shortcuts", tok, "", nil)
	if !strings.Contains(rr.Body.String(), `"input":true`) || !strings.Contains(rr.Body.String(), "Texte à taper") {
		t.Fatal(rr.Body.String())
	}
	// la télécommande envoie le texte : pas de fenêtre sur le PC, collé au curseur
	rr = bridgeReq(t, h, "POST", "/api/run/dic", tok, "application/json", strings.NewReader(`{"input":"Bonjour à tous"}`))
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	ev := strings.Join(p.EventsCopy(), "\n")
	if !strings.Contains(ev, `presse-papier ← "Bonjour à tous"`) || !strings.Contains(ev, "touches \"ctrl+v\"") || strings.Contains(ev, "question") {
		t.Fatal(ev)
	}

	// Sans l'heure du téléphone (ou trop ancienne) : refusé, rien ne part.
	if rr := bridgeReq(t, h, "POST", "/api/power/shutdown", tok, "", nil); rr.Code != 409 {
		t.Fatal("demande sans heure", rr.Code)
	}
	if rr := bridgeReq(t, h, "POST", "/api/power/format-c", tok, "", nil); rr.Code != 404 {
		t.Fatal(rr.Code)
	}
	if rr := bridgeReq(t, h, "POST", "/api/power/sleep", "", "", nil); rr.Code != 401 {
		t.Fatal("sans jeton", rr.Code)
	}
	c := app.store.Config()
	c.NoPowerButtons = true
	_ = app.store.SetConfig(c)
	if rr := bridgeReq(t, h, "POST", "/api/power/sleep", tok, "", nil); rr.Code != 403 {
		t.Fatal("désactivé", rr.Code)
	}
	sleepMs(1500) // laisse « Coller un texte » remettre le presse-papier avant le test suivant
}

func TestLocalPeerOnly(t *testing.T) {
	for addr, want := range map[string]bool{
		"192.168.1.5:1": true, "10.0.0.2:1": true, "172.20.1.1:1": true, "100.101.2.3:1": true,
		"127.0.0.1:1": true, "[fe80::1]:1": true, "[fd00::5]:1": true,
		"8.8.8.8:1": false, "203.0.113.9:1": false, "[2a01:cb00::1]:1": false,
	} {
		if localPeer(addr) != want {
			t.Errorf("%s : %v", addr, !want)
		}
	}
	app, _ := setup(t)
	h := app.bridge.routes()
	req := httptest.NewRequest("GET", "/api/ping", nil)
	req.RemoteAddr = "8.8.8.8:4000"
	req.Header.Set("X-Token", app.store.Config().Token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatal(rr.Code)
	}
}

func TestPasteKeepsImage(t *testing.T) {
	app, p := setup(t)
	_ = p.ClipboardSetImagePNG(pngBytes(10, 10))
	r := run1(t, app, "", act("paste_text", "text", "salut", "restore", "true"))
	if !r.OK {
		t.Fatal(r.Error)
	}
	for i := 0; i < 50; i++ {
		if img, _ := p.ClipboardImagePNG(); img != nil {
			sleepMs(100)
			return
		}
		sleepMs(20)
	}
	t.Fatal("image du presse-papier perdue")
}

func TestHardening(t *testing.T) {
	app, pl := setup(t)
	// JPEG piégé : plus de plantage
	bad := []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x0F, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 0x2A, 0, 0, 0, 0, 0}
	if exifOrientation(bad) != 1 {
		t.Fatal("orientation")
	}
	for _, a := range []Action{act("random", "min", "1", "max", "1e30"), act("repeat", "count", "1e30"), act("wait", "seconds", "dix")} {
		acts := []Action{a}
		if a.Type == "repeat" {
			acts = append(acts, act("endrepeat"))
		}
		if r := run1(t, app, "", acts...); r.OK && a.Type != "random" {
			t.Fatalf("%s accepté", a.Type)
		}
	}
	if r := run1(t, app, "", act("wait", "seconds", "0,1 min")); !r.OK {
		t.Fatal(r.Error)
	}
	// CSV lisible dans Excel
	dir := t.TempDir()
	csv := filepath.Join(dir, "p.csv")
	run1(t, app, "", act("file_append", "path", csv, "text", "Arrivée;9h", "mode", "append"))
	run1(t, app, "", act("file_append", "path", csv, "text", "Départ;18h", "mode", "append"))
	if b, _ := os.ReadFile(csv); !strings.HasPrefix(string(b), "\uFEFFArrivée") || strings.Count(string(b), "\uFEFF") != 1 {
		t.Fatalf("%q", b)
	}
	// automatisation : l'entrée n'est pas prise pour une réponse
	app.engine.Run(&Shortcut{ID: "u", Name: "U", Actions: []Action{act("ask", "prompt", "?")}}, `E:\`, "automatisation")
	if !strings.Contains(strings.Join(pl.EventsCopy(), "|"), "question") {
		t.Fatal("entrée consommée par Demander")
	}
	// uniquePath ne boucle plus
	if p := uniquePath(filepath.Join(dir, "absent", "x"), "a.txt"); p == "" {
		t.Fatal("vide")
	}
}

func TestOutboxServeHeaders(t *testing.T) {
	app, _ := setup(t)
	it, err := app.outbox.AddBytes("page.html", []byte("<script>alert(1)</script>"))
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	app.outbox.Serve(rr, httptest.NewRequest("GET", "/api/outbox/"+it.ID, nil), it.ID)
	if !strings.HasPrefix(rr.Header().Get("Content-Disposition"), "attachment") || rr.Header().Get("Content-Security-Policy") != "sandbox" {
		t.Fatal(rr.Header())
	}
}

func TestConfigPatchKeepsOtherFields(t *testing.T) {
	app, _ := setup(t)
	c := app.store.Config()
	c.SendTo = true
	_ = app.store.SetConfig(c)
	app.bridge = &Bridge{app: app}
	req := httptest.NewRequest("PUT", "/api/config", strings.NewReader(`{"noPowerButtons":true}`))
	rr := httptest.NewRecorder()
	app.hConfig(rr, req)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	got := app.store.Config()
	if !got.NoPowerButtons || !got.SendTo || len(got.SortRules) == 0 {
		t.Fatalf("%+v", got)
	}
}

func sleepMs(n int) { time.Sleep(time.Duration(n) * time.Millisecond) }
