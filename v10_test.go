//go:build !windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mdnsQuery(name string, qtype uint16, qu bool) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b[0:], 0x1234)
	binary.BigEndian.PutUint16(b[4:], 1)
	b = appendName(b, name)
	b = binary.BigEndian.AppendUint16(b, qtype)
	class := uint16(1)
	if qu {
		class |= 0x8000
	}
	return binary.BigEndian.AppendUint16(b, class)
}

func TestMDNSPackets(t *testing.T) {
	name := "declic-mon-pc.local"
	q, ok := parseMDNSQuery(mdnsQuery("DECLIC-Mon-PC.local", 1, true), name)
	if !ok || !q.Unicast || q.ID != 0x1234 {
		t.Fatalf("question A non reconnue : %+v %v", q, ok)
	}
	if _, ok := parseMDNSQuery(mdnsQuery("autre.local", 1, false), name); ok {
		t.Fatal("répond pour un autre nom")
	}
	if _, ok := parseMDNSQuery(mdnsQuery(name, 28, false), name); ok {
		t.Fatal("répond à une question IPv6")
	}
	ans := buildMDNSAnswer(7, name, []net.IP{net.IPv4(192, 168, 1, 20)})
	if binary.BigEndian.Uint16(ans[6:]) != 1 || !strings.HasSuffix(string(ans), string([]byte{192, 168, 1, 20})) {
		t.Fatalf("réponse mal formée : %x", ans)
	}
	n, _, err := readName(ans, 12)
	if err != nil || n != name {
		t.Fatalf("nom dans la réponse : %q %v", n, err)
	}
	if ln := localName(); !strings.HasPrefix(ln, "declic-") || !strings.HasSuffix(ln, ".local") || strings.ContainsAny(ln, " _ÉéÀ") {
		t.Fatalf("nom local : %q", ln)
	}
}

func TestHelloCORSAndPairing(t *testing.T) {
	app, _ := setup(t)
	h := app.bridge.routes()
	cfg := app.store.Config()

	// Présentation sans jeton, lisible depuis la télécommande d'un autre PC.
	rr := bridgeReq(t, h, "GET", "/hello", "", "", nil)
	var hi map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &hi)
	if rr.Code != 200 || hi["pcId"] != cfg.PCID || rr.Header().Get("Access-Control-Allow-Origin") != "*" || strings.Contains(rr.Body.String(), cfg.Token) {
		t.Fatalf("hello : %d %s", rr.Code, rr.Body)
	}
	if rr := bridgeReq(t, h, "OPTIONS", "/api/shortcuts", "", "", nil); rr.Code != 204 {
		t.Fatalf("pré-vérification CORS : %d", rr.Code)
	}
	if rr := bridgeReq(t, h, "GET", "/api/shortcuts", "", "", nil); rr.Code != 401 {
		t.Fatalf("le jeton doit rester exigé : %d", rr.Code)
	}

	// Un site web ouvert sur le téléphone ne peut pas demander l'accès.
	evil := httptest.NewRequest("POST", "/pair", strings.NewReader(`{}`))
	evil.RemoteAddr = "192.168.1.42:5555"
	evil.Header.Set("Origin", "https://site-piege.example")
	ev := httptest.NewRecorder()
	h.ServeHTTP(ev, evil)
	if ev.Code != 403 {
		t.Fatalf("demande d'un site web : %d", ev.Code)
	}
	// Demande d'accès : pas de jeton tant que le PC n'a pas dit oui.
	rr = bridgeReq(t, h, "POST", "/pair", "", "application/json", strings.NewReader(`{"device":"iPhone"}`))
	var req map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &req)
	if rr.Code != 200 || len(req["code"]) != 4 || req["id"] == "" {
		t.Fatalf("pair : %d %s", rr.Code, rr.Body)
	}
	// Le téléphone réessaie : l'ancienne demande est remplacée.
	rr = bridgeReq(t, h, "POST", "/pair", "", "application/json", strings.NewReader(`{"device":"iPhone"}`))
	old := req["id"]
	_ = json.Unmarshal(rr.Body.Bytes(), &req)
	if rr.Code != 200 || req["id"] == old {
		t.Fatalf("nouvelle demande : %d %s", rr.Code, rr.Body)
	}
	if rr := bridgeReq(t, h, "GET", "/pair/"+old, "", "", nil); !strings.Contains(rr.Body.String(), "expired") {
		t.Fatalf("ancienne demande toujours active : %s", rr.Body)
	}
	if rr := bridgeReq(t, h, "GET", "/pair/"+req["id"], "", "", nil); strings.Contains(rr.Body.String(), cfg.Token) || !strings.Contains(rr.Body.String(), "pending") {
		t.Fatalf("jeton donné avant accord : %s", rr.Body)
	}
	ed := http.NewServeMux()
	app.pairEditorRoutes(ed)
	r2 := httptest.NewRecorder()
	ed.ServeHTTP(r2, httptest.NewRequest("POST", "/api/pair/"+req["id"], strings.NewReader(`{"accept":true}`)))
	if r2.Code != 200 {
		t.Fatalf("accord : %d %s", r2.Code, r2.Body)
	}
	rr = bridgeReq(t, h, "GET", "/pair/"+req["id"], "", "", nil)
	var st map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st["state"] != "ok" || st["token"] != cfg.Token || st["pcId"] != cfg.PCID {
		t.Fatalf("après accord : %s", rr.Body)
	}
	if rr := bridgeReq(t, h, "GET", "/pair/"+req["id"], "", "", nil); strings.Contains(rr.Body.String(), cfg.Token) {
		t.Fatal("le jeton ne doit être donné qu'une fois")
	}

	// Le téléphone a joint le PC par son nom : les adresses l'utilisent.
	if rr := bridgeReq(t, h, "POST", "/api/localok", cfg.Token, "", nil); rr.Code != 200 || !app.store.Config().LocalOK {
		t.Fatalf("localok : %d", rr.Code)
	}
	app.store.UpdateConfig(func(c *Config) { c.BridgeEnabled = true })
	if b := app.bridgeBase(); b != "" && !strings.Contains(b, ".local:") {
		t.Fatalf("adresse : %q", b)
	}
}

func TestTrash(t *testing.T) {
	app, _ := setup(t)
	list := app.store.List()
	sc := list[0]
	app.store.UpdateConfig(func(c *Config) {
		c.LauncherPages = []LauncherPage{{ID: "favoris", Name: "Favoris", Items: []string{sc.ID}}}
	})
	if _, err := app.store.Delete(sc.ID); err != nil {
		t.Fatal(err)
	}
	tr := app.store.Trash()
	if len(tr) != 1 || tr[0].Shortcut.ID != sc.ID || len(tr[0].Pages) != 1 {
		t.Fatalf("corbeille : %+v", tr)
	}
	back, err := app.store.Restore(sc.ID)
	if err != nil || back.Name != sc.Name {
		t.Fatalf("restauration : %v", err)
	}
	if _, ok := app.store.Get(sc.ID); !ok || len(app.store.Trash()) != 0 {
		t.Fatal("le raccourci n'est pas revenu")
	}
	if items := app.store.Config().LauncherPages[0].Items; len(items) != 1 || items[0] != sc.ID {
		t.Fatalf("page du lanceur : %v", items)
	}
	// Survit à un redémarrage, puis vidage.
	_, _ = app.store.Delete(sc.ID)
	st2, _ := OpenStore(app.store.dir)
	if len(st2.Trash()) != 1 {
		t.Fatal("corbeille perdue au redémarrage")
	}
	_ = app.store.Purge("")
	if len(app.store.Trash()) != 0 {
		t.Fatal("corbeille non vidée")
	}
}

func TestExpander(t *testing.T) {
	var x expander
	x.Set(cleanAbbrevs([]Abbrev{{Key: ";a", Text: "court"}, {Key: ";adr", Text: "12 rue du Port"}, {Key: ";off", Text: "x", Disabled: true}, {Key: ";", Text: "trop court"}, {Key: ";adr", Text: "doublon"}}))
	type res struct {
		a     Abbrev
		after string
		ok    bool
	}
	feed := func(s string) res {
		var last res
		for _, r := range s {
			if a, after, hit := x.Feed(r); hit {
				last = res{a, after, true}
			}
		}
		return last
	}
	if r := feed("bonjour ;adr"); !r.ok || r.a.Text != "12 rue du Port" || r.after != "" {
		t.Fatalf("la plus longue doit gagner : %+v", r)
	}
	x.Reset()
	if r := feed(";a "); !r.ok || r.a.Key != ";a" || r.after != " " {
		t.Fatalf("courte suivie d'un espace : %+v", r)
	}
	x.Reset()
	if r := feed(";ad,"); !r.ok || r.a.Key != ";a" || r.after != "d," {
		t.Fatalf("courte puis autre chose : %+v", r)
	}
	x.Reset()
	if r := feed(";of"); r.ok {
		t.Fatal("abréviation désactivée déclenchée")
	}
	x.Reset()
	if r := feed(";;"); r.ok {
		t.Fatal("abréviation d'un seul caractère déclenchée")
	}
	x.Set([]Abbrev{{Key: ";mail", Text: "moi@exemple.fr"}})
	feed(";maix")
	x.Backspace()
	if r := feed("l"); !r.ok || r.a.Text != "moi@exemple.fr" {
		t.Fatalf("après retour arrière : %+v", r)
	}
	app, _ := setup(t)
	if s := app.expandAbbrev("Le {{date}}"); strings.Contains(s, "{{") {
		t.Fatalf("variable non remplacée : %q", s)
	}
}

func TestSelectionActions(t *testing.T) {
	cases := map[string]string{"upper": "BONJOUR ÉTÉ", "lower": "bonjour été", "title": "Bonjour Été", "sentence": "Bonjour été"}
	for id, want := range cases {
		if got, ok := transformSelection(id, "bonjour ÉTÉ"); !ok || got != want {
			t.Errorf("%s : %q", id, got)
		}
	}
	if got := cleanSpaces("  deux   espaces \r\n\r\n\r\n  ligne  "); got != "deux espaces\n\nligne" {
		t.Errorf("nettoyage : %q", got)
	}
	app, _ := setup(t)
	selMu.Lock()
	curSel = &selection{ID: "abc", Text: "https://exemple.fr", Window: 1, At: time.Now()}
	selMu.Unlock()
	acts := app.selActionsFor("https://exemple.fr")
	hasOpen := false
	for _, a := range acts {
		hasOpen = hasOpen || a.ID == "open"
	}
	if !hasOpen {
		t.Fatal("« Ouvrir le lien » attendu pour un lien")
	}
	if _, err := app.runSelection("autre", "upper"); err == nil {
		t.Fatal("sélection d'un autre identifiant acceptée")
	}
	if msg, err := app.runSelection("abc", "count"); err != nil || !strings.Contains(msg, "1 mot") {
		t.Fatalf("compter : %q %v", msg, err)
	}
	if _, err := app.runSelection("abc", "phone"); err != nil || len(app.outbox.List()) == 0 {
		t.Fatalf("envoi au téléphone : %v", err)
	}
}
