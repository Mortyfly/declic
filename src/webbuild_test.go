package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// À numéro égal, l'empreinte change avec l'interface ; sinon elle ne bouge pas.
func TestWebBuildFollowsFiles(t *testing.T) {
	web := func(name, text string) fstest.MapFS {
		return fstest.MapFS{"remote.html": {Data: []byte("page")}, name: {Data: []byte(text)}}
	}
	ref := hashWeb(web("js/a.js", "1"))
	if len(ref) != 12 || ref != hashWeb(web("js/a.js", "1")) {
		t.Fatalf("empreinte instable : %q", ref)
	}
	if ref == hashWeb(web("js/a.js", "2")) || ref == hashWeb(web("js/b.js", "1")) {
		t.Fatal("un fichier modifié ou renommé doit changer l'empreinte")
	}
	t.Setenv("DECLIC_WEBDIR", "")
	if b := webBuild(); len(b) != 12 || b != webBuild() {
		t.Fatalf("empreinte de l'exe : %q", b)
	}
}

// La page reçoit la même empreinte que celle annoncée par le ping.
func TestRemotePageCarriesBuild(t *testing.T) {
	app := shareApp(t)
	tok := app.store.Config().Token
	h := (&Bridge{app: app}).routes()
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = "192.168.1.42:5555"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	page := get("/r/" + tok).Body.String()
	ping := get("/api/ping?t=" + tok).Body.String()
	b := webBuild()
	if !strings.Contains(page, `BUILD = "`+b+`"`) || !strings.Contains(page, "/static/widget-big.js?v="+b) || strings.Contains(page, "{{BUILD}}") {
		t.Error("empreinte absente de la page")
	}
	if !strings.Contains(ping, `"build":"`+b+`"`) || !strings.Contains(ping, `"version":"`+version+`"`) {
		t.Errorf("ping : %s", ping)
	}
	if c := get("/static/widget-big.js?v=" + b).Code; c != 200 {
		t.Error("script :", c)
	}
}
