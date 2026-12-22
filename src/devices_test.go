//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestDevicesPages(t *testing.T) {
	app, _ := setup(t)
	for _, id := range []string{"k1", "k2", "k3"} {
		_ = app.store.Put(&Shortcut{ID: id, Name: id, Remote: true, Actions: []Action{{Type: "notify", Params: map[string]string{"message": "x"}}}})
	}
	c := app.store.Config()
	c.LauncherPages = []LauncherPage{{ID: "p1", Name: "Jeu", Items: []string{"k1", "k2", "w:media"}, Sizes: map[string]string{"w:media": "l"}, PhoneSizes: map[string]string{"w:media": "w"}}}
	_ = app.store.SetConfig(c)
	h := app.bridge.routes()
	tok := app.store.Config().Token
	do := func(dev, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "192.168.1.42:5555"
		req.Header.Set("X-Token", tok)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if dev != "" {
			req.Header.Set("X-Declic-Device", dev)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("%s %s : %d %s", method, path, rr.Code, rr.Body)
		}
		return rr
	}
	type pg struct {
		ID       string            `json:"id"`
		Items    []string          `json:"items"`
		Cols     int               `json:"cols"`
		ColsLand int               `json:"colsLand"`
		Sizes    map[string]string `json:"sizes"`
		Where    string            `json:"where"`
		Full     string            `json:"full"`
		Idle     int               `json:"idle"`
	}
	pagesOf := func(dev string) []pg {
		var out []pg
		_ = json.Unmarshal(do(dev, "GET", "/api/pages", "").Body.Bytes(), &out)
		return out
	}
	tel, ipad := "telephone0001", "ipadessai0001"
	do(tel, "POST", "/api/device", `{"id":"`+tel+`","name":"iPhone","kind":"phone"}`)
	do(ipad, "POST", "/api/device", `{"id":"`+ipad+`","name":"iPad","kind":"tablet"}`)
	if n := len(app.store.Config().Devices); n != 2 {
		t.Fatal("appareils :", n)
	}
	// L'iPad range la page et agrandit un widget : ni le PC ni le téléphone ne bougent.
	do(ipad, "POST", "/api/pages/p1/layout", `{"items":["w:media","k2","k1"],"sizes":{"w:media":"xl"}}`)
	do(ipad, "POST", "/api/pages/p1/settings", `{"cols":4,"colsLand":7}`)
	ip := pagesOf(ipad)[0]
	if strings.Join(ip.Items, ",") != "w:media,k2,k1" || ip.Sizes["w:media"] != "xl" || ip.Cols != 4 || ip.ColsLand != 7 {
		t.Fatalf("iPad : %+v", ip)
	}
	tp := pagesOf(tel)[0]
	if strings.Join(tp.Items, ",") != "k1,k2,w:media" || tp.Sizes["w:media"] != "w" || tp.ColsLand != 0 {
		t.Fatalf("téléphone : %+v", tp)
	}
	p := app.store.Config().LauncherPages[0]
	if strings.Join(p.Items, ",") != "k1,k2,w:media" || p.Sizes["w:media"] != "l" {
		t.Fatalf("PC : %+v", p)
	}
	// Un seul widget en plein sur l'iPad : les autres gardent la grille.
	do(ipad, "POST", "/api/pages/p1/settings", `{"full":"w:media","idle":5}`)
	if a, b := pagesOf(ipad)[0], pagesOf(tel)[0]; a.Full != "w:media" || a.Idle != 5 || b.Idle != 0 || len(a.Items) != 3 || b.Full != "" || app.store.Config().LauncherPages[0].Full != "" {
		t.Fatalf("en plein : %+v %+v", a, b)
	}
	// Choisi sur le PC, il vaut partout sauf où l'appareil a son choix.
	do(ipad, "POST", "/api/pages/p1/settings", `{"full":""}`)
	_ = app.store.UpdateConfig(func(c *Config) { c.LauncherPages[0].Full = "w:clock" })
	if a, b := pagesOf(ipad)[0], pagesOf(tel)[0]; a.Full != "" || b.Full != "w:clock" {
		t.Fatalf("en plein partout : %+v %+v", a, b)
	}
	_ = app.store.UpdateConfig(func(c *Config) { c.LauncherPages[0].Full = "" })
	// Une page créée sur le téléphone n'apparaît que sur lui.
	do(tel, "POST", "/api/pages", `{"name":"Perso"}`)
	if len(pagesOf(tel)) != 2 || len(pagesOf(ipad)) != 1 {
		t.Fatal("page propre au téléphone visible ailleurs")
	}
	// Masquer une page commune sur l'iPad : le téléphone la garde.
	do(ipad, "POST", "/api/pages/p1/settings", `{"hide":true}`)
	if len(pagesOf(ipad)) != 0 || len(pagesOf(tel)) != 2 || app.store.Config().LauncherPages[0].Where != "" {
		t.Fatal("masquer sur un appareil")
	}
	// Oublier l'iPad depuis le PC : ses réglages s'en vont.
	api := http.NewServeMux()
	api.HandleFunc("PUT /api/config", app.hConfig)
	rr := httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("PUT", "/api/config", strings.NewReader(`{"devices":[{"id":"`+tel+`","name":"Mon iPhone"},{"id":"inventé123456","name":"x"}]}`)))
	cfg := app.store.Config()
	if rr.Code != 200 || len(cfg.Devices) != 1 || cfg.Devices[0].Name != "Mon iPhone" || cfg.LauncherPages[0].Devices[ipad] != nil {
		t.Fatalf("oublier : %d %+v %+v", rr.Code, cfg.Devices, cfg.LauncherPages[0].Devices)
	}
	// Le nom donné sur le PC reste.
	do(tel, "POST", "/api/device", `{"id":"`+tel+`","name":"iPhone","kind":"tablet"}`)
	if app.store.Config().Devices[0].Name != "Mon iPhone" {
		t.Fatal("nom écrasé")
	}
}

// Les en-têtes envoyés par la télécommande doivent passer le contrôle CORS :
// sinon tout appel vers un autre PC, ou vers « nom.local », échoue.
func TestRemoteHeadersAllowedByCORS(t *testing.T) {
	app, _ := setup(t)
	h := app.bridge.routes()
	req := httptest.NewRequest("OPTIONS", "/api/media", nil)
	req.RemoteAddr = "192.168.1.42:5555"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	allowed := strings.ToLower(rr.Header().Get("Access-Control-Allow-Headers"))
	allowed += strings.ToLower(rr.Header().Get("Access-Control-Expose-Headers")) // ceux qu'elle lit dans les réponses
	page := readWeb("remote.html")
	for _, m := range regexp.MustCompile(`"(X-[A-Za-z-]+)"`).FindAllStringSubmatch(page, -1) {
		if !strings.Contains(allowed, strings.ToLower(m[1])) {
			t.Errorf("en-tête %s non autorisé (CORS) : %q", m[1], allowed)
		}
	}
}

func TestVPNNames(t *testing.T) {
	for _, n := range []string{"nordlynx", "protonvpn", "wireguard tunnel", "openvpn tap-windows6", "mullvad"} {
		if !vpnName(n) {
			t.Error("VPN non reconnu :", n)
		}
	}
	for _, n := range []string{"wi-fi", "ethernet", "ethernet 2", "connexion au réseau local"} {
		if vpnName(n) {
			t.Error("pris pour un VPN :", n)
		}
	}
}
