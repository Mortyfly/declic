package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func freshWeb(t *testing.T) *webHub {
	web.mu.Lock()
	web.on, web.token, web.shown = true, strings.Repeat("k", 48), ""
	web.tabs, web.sent = map[string]*webTab{}, map[int]*webCmd{}
	web.mu.Unlock()
	t.Cleanup(func() {
		web.mu.Lock()
		web.on = false
		web.tabs = map[string]*webTab{}
		web.mu.Unlock()
	})
	return &web
}

func TestWebMerge(t *testing.T) {
	h := freshWeb(t)
	yes := true
	h.setState("a", "www.youtube.com", &webState{App: "YouTube", Title: "Ma vidéo", Artist: "Chaîne", Playing: true, Pos: 5000, Dur: 60000, Art: []string{"https://i.ytimg.com/vi/x/maxresdefault.jpg", "https://pirate.example/a.jpg"},
		Queue: []queueItem{{ID: "1", Title: "Ma vidéo", Current: true}, {ID: "2", Title: "Suite", Art: "http://192.168.1.1/x"}}, Ops: []string{"play"}})
	h.setState("b", "flavibot.xyz", &webState{App: "FlaviBot", Title: "Chanson", Playing: true, Away: true, Music: true, Shuffle: &yes})
	h.setState("c", "www.youtube.com", &webState{App: "YouTube", Title: "Autre", Playing: false})

	m, err := h.merge(MediaInfo{Playing: true, Title: "Ma vidéo", App: "Helium.BEN7", Art: "w1"}, nil)
	if err != nil || m.Site != "YouTube" || m.App != "Helium.BEN7" || m.Artist != "Chaîne" || m.PositionMs < 5000 || !strings.HasPrefix(m.Art, "w") || m.Art == "w1" || m.away {
		t.Fatalf("%+v %v", m, err)
	}
	q, ops := h.queue(m.web)
	if len(q) != 2 || q[1].Art != "" || len(ops) != 1 || len(h.tabs["a"].st.Art) != 1 {
		t.Errorf("liste : %+v %v", q, ops)
	}
	// Un vrai lecteur du PC joue : il passe avant tout onglet.
	if m, _ = h.merge(MediaInfo{Playing: true, Title: "Ma vidéo", App: "Cider"}, nil); m.Site != "" {
		t.Errorf("Cider doit rester affiché : %+v", m)
	}
	// Une autre vidéo du navigateur, sans onglet autorisé.
	if m, _ = h.merge(MediaInfo{Playing: true, Title: "Inconnue", App: "Chrome"}, nil); m.Site != "" {
		t.Errorf("onglet inconnu : %+v", m)
	}
	// Rien ne joue côté Windows : FlaviBot s'affiche, YouTube arrêté.
	h.setState("a", "www.youtube.com", nil)
	if m, err = h.merge(MediaInfo{Title: "Vieux", App: "Cider"}, nil); m.Site != "FlaviBot" || m.App != "FlaviBot" || !m.away || !m.isMusic() || !m.Shuffle {
		t.Errorf("FlaviBot : %+v %v", m, err)
	}
	// Mis en pause, il reste affiché ; Windows qui rejoue reprend la place.
	h.setState("b", "flavibot.xyz", &webState{App: "FlaviBot", Title: "Chanson", Away: true})
	if m, _ = h.merge(MediaInfo{Title: "Vieux", App: "Cider"}, nil); m.Site != "FlaviBot" {
		t.Errorf("FlaviBot en pause : %+v", m)
	}
	// Onglet muet depuis longtemps : oublié.
	h.mu.Lock()
	h.tabs["b"].seen = time.Now().Add(-2 * webAlive)
	h.mu.Unlock()
	if m, _ = h.merge(MediaInfo{Title: "Vieux", App: "Cider"}, nil); m.Site != "" {
		t.Errorf("onglet mort : %+v", m)
	}
}

func TestWebCommands(t *testing.T) {
	h := freshWeb(t)
	h.setState("a", "x", &webState{App: "Deezer", Title: "T", Playing: true})
	if err := h.run("a", webCmd{Op: "next"}); err != errWebGone {
		t.Errorf("personne n'attend : %v", err)
	}
	got := make(chan *webCmd, 1)
	go func() {
		c := h.next("a", nil, 3*time.Second)
		got <- c
		if c != nil {
			h.finish(c.N, true)
		}
	}()
	if err := h.run("a", webCmd{Op: "seek", Ms: 42}); err != nil {
		t.Errorf("commande : %v", err)
	}
	if c := <-got; c == nil || c.Op != "seek" || c.Ms != 42 { // et pas le « next » abandonné
		t.Errorf("reçu : %+v", c)
	}
	go func() {
		if c := h.next("a", nil, 3*time.Second); c != nil {
			h.finish(c.N, false)
		}
	}()
	if err := h.run("a", webCmd{Op: "remove"}); err != errWebRefused {
		t.Errorf("refus : %v", err)
	}
	// Plus rien dans l'onglet, puis un nouveau morceau : l'ancienne attente se
	// termine, sinon les commandes suivantes se perdraient.
	end := make(chan bool)
	go func() { h.next("a", nil, 20*time.Second); close(end) }()
	time.Sleep(50 * time.Millisecond)
	h.setState("a", "x", nil)
	h.setState("a", "x", &webState{App: "Deezer", Title: "U", Playing: true})
	select {
	case <-end:
	case <-time.After(2 * time.Second):
		t.Error("attente restée sur l'ancien état")
	}
}

func TestWebExtDoor(t *testing.T) {
	h := freshWeb(t)
	srv := extHandler()
	call := func(method, path, key, origin string, body any) int {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("X-Declic-Ext", key)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w.Code
	}
	good, ours := h.token, "chrome-extension://"+extID
	for _, c := range []struct {
		key, origin string
		want        int
	}{{good, ours, 200}, {good, "", 200}, {"", ours, 403}, {"faux", ours, 403}, {good, "https://site.example", 403}, {good, "chrome-extension://autre", 403}} {
		if got := call("GET", "/ext/hello", c.key, c.origin, nil); got != c.want {
			t.Errorf("%q %q : %d", c.key, c.origin, got)
		}
	}
	if call("POST", "/ext/state", good, ours, map[string]any{"tab": "1", "state": webState{App: "Deezer", Title: "T"}}) != 200 || len(h.tabs) != 1 {
		t.Error("état non reçu")
	}
	if call("POST", "/ext/state", good, ours, map[string]any{"tab": "1", "state": webState{App: "Deezer", Title: strings.Repeat("x", 300<<10)}}) != 400 {
		t.Error("état énorme accepté")
	}
	h.mu.Lock()
	h.on = false
	h.mu.Unlock()
	if call("GET", "/ext/hello", good, ours, nil) != 403 {
		t.Error("extension coupée dans Declic : tout doit être refusé")
	}
}

func TestWebArtHosts(t *testing.T) {
	for u, ok := range map[string]bool{"https://i.ytimg.com/vi/x/hq720.jpg": true, "https://cdn-images.dzcdn.net/a": true, "http://i.ytimg.com/a": false, "https://ytimg.com.pirate.example/a": false,
		"https://i.ytimg.com:8443/a": false, "https://127.0.0.1/a": false, "https://a@i.ytimg.com/a": false, "": false} {
		if webArtOK(u) != ok {
			t.Errorf("%q : %v attendu", u, ok)
		}
	}
	if r, _ := http.NewRequest("GET", "https://pirate.example/", nil); webArtHTTP.CheckRedirect(r, nil) == nil {
		t.Error("renvoi vers un autre serveur suivi")
	}
}

func TestWriteExtension(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ext")
	key, err := writeExtension(dir, 8786)
	if err != nil || len(key) < 32 {
		t.Fatal(key, err)
	}
	for _, f := range []string{"manifest.json", "sw.js", "_locales/fr/messages.json", "icon-64.png", extLink} {
		if !fileExistsTest(filepath.Join(dir, f)) {
			t.Errorf("%s absent", f)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "sw.js"), []byte("vieux"), 0o600)
	again, err := writeExtension(dir, 9000)
	b, _ := os.ReadFile(filepath.Join(dir, "sw.js"))
	l, _ := os.ReadFile(filepath.Join(dir, extLink))
	if err != nil || again != key || string(b) == "vieux" || !strings.Contains(string(l), "9000") {
		t.Errorf("mise à jour : %v %s", err, l)
	}
	if extVersion() == "" {
		t.Error("version de l'extension illisible")
	}
}

func fileExistsTest(p string) bool { _, err := os.Stat(p); return err == nil }
