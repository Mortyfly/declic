//go:build !windows

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPairRateLimit(t *testing.T) {
	app, _ := setup(t)
	pairs.asks = nil
	defer func() { pairs.asks = nil }()
	h := app.bridge.routes()
	for i := range 6 {
		rr := bridgeReq(t, h, "POST", "/pair", "", "application/json", strings.NewReader(`{"device":"x"}`))
		if want := map[bool]int{true: 200, false: 429}[i < 5]; rr.Code != want {
			t.Fatalf("demande %d : %d", i+1, rr.Code)
		}
	}
}

func TestLanOrigin(t *testing.T) {
	app, _ := setup(t)
	h := app.bridge.routes()
	for o, ok := range map[string]bool{
		"": true, "http://pc-salon.local:8787": true, "http://192.168.1.10:8787": true, "http://PC-SALON:8787": true,
		"http://pc.tail1234.ts.net:8787": true, "http://100.101.1.2:8787": true, "http://[fe80::1]:8787": true,
		"https://exemple.com": false, "http://exemple.com": false, "http://8.8.8.8": false, "null": false, "http://local.exemple.com": false,
	} {
		req := httptest.NewRequest("GET", "/hello", nil)
		req.RemoteAddr = "192.168.1.42:5555"
		if o != "" {
			req.Header.Set("Origin", o)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if (rr.Code == 200) != ok || (!ok && strings.Contains(rr.Body.String(), "pcId")) {
			t.Errorf("origine %q : %d", o, rr.Code)
		}
	}
}

func TestHookUnknownAddress(t *testing.T) {
	app, _ := setup(t)
	h := app.bridge.routes()
	id := "adresse-inventee-0123456789"
	for range 40 {
		if rr := bridgeReq(t, h, "POST", "/hook/"+id, "", "", nil); rr.Code != 404 {
			t.Fatalf("adresse inconnue : %d", rr.Code)
		}
	}
	if _, kept := hookCalls.Load(id); kept {
		t.Fatal("une adresse inventée ne doit rien laisser en mémoire")
	}
}

func TestBodyTextForm(t *testing.T) {
	form := url.Values{"text": {"été & hiver"}}.Encode()
	r := httptest.NewRequest("POST", "/", strings.NewReader(form))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if got := bodyText(r); got != "été & hiver" {
		t.Fatalf("formulaire : %q", got)
	}
}

// Le paramètre d'une action ne peut pas détourner l'adresse des réglages (et le
// jeton qui part avec).
func TestPluginBaseIgnoresParams(t *testing.T) {
	var good, evil atomic.Int32
	srv := func(n *atomic.Int32) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1) }))
		t.Cleanup(s.Close)
		return s
	}
	a, b := srv(&good), srv(&evil)
	p := newHTTPPlugin(&PluginManifest{Name: "x", HTTP: &HTTPSpec{Base: "http://{{host}}", Headers: map[string]string{"Authorization": "{{token}}"}}})
	p.settings = map[string]string{"host": strings.TrimPrefix(a.URL, "http://"), "token": "secret"}
	if _, err := p.request(context.Background(), "GET", "/x", "", nil, map[string]string{"host": strings.TrimPrefix(b.URL, "http://")}); err != nil {
		t.Fatal(err)
	}
	if good.Load() != 1 || evil.Load() != 0 {
		t.Fatalf("requêtes : réglages %d, paramètre %d", good.Load(), evil.Load())
	}
}

func TestPasteRestoresClipboard(t *testing.T) {
	_, p := setup(t)
	clip := func() string { s, _ := p.ClipboardGet(); return s }
	_ = p.ClipboardSet("à moi")
	for _, s := range []string{"un", "deux", "trois"} { // plus vite que la remise en place
		if err := pasteOver(s, true); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(900 * time.Millisecond)
	if clip() != "à moi" {
		t.Fatalf("après trois collages : %q", clip())
	}
	_ = pasteOver("un", true)
	_ = p.ClipboardSet("copié entre-temps")
	time.Sleep(900 * time.Millisecond)
	if clip() != "copié entre-temps" {
		t.Fatalf("une copie faite entre-temps a été écrasée : %q", clip())
	}
	_ = pasteOver("reste", false)
	time.Sleep(900 * time.Millisecond)
	if clip() != "reste" {
		t.Fatalf("sans remise en place : %q", clip())
	}
}
