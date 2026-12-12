//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestFactoryReset(t *testing.T) {
	app, p := setup(t)
	docs := t.TempDir()
	p.Folders = map[string]string{"documents": docs}
	app.bridge = &Bridge{app: app}
	_ = app.store.Put(&Shortcut{ID: "perso", Name: "Mon raccourci", Menu: &FileMenu{Types: "pdf"}})
	c := app.store.Config()
	c.Onboarded, c.Autostart, c.SendTo = true, true, true
	_ = app.store.SetConfig(c)
	oldToken := c.Token

	// Réinitialisation en gardant les raccourcis
	rr := httptest.NewRecorder()
	app.hReset(rr, httptest.NewRequest("POST", "/api/reset", strings.NewReader(`{"keepShortcuts":true}`)))
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	var res struct{ Backup string }
	_ = json.Unmarshal(rr.Body.Bytes(), &res)
	if st, err := os.Stat(res.Backup); err != nil || st.Size() == 0 || !strings.HasPrefix(res.Backup, docs) {
		t.Fatal("sauvegarde absente", res.Backup, err)
	}
	cfg := app.store.Config()
	if cfg.Onboarded || cfg.Autostart || cfg.Token == oldToken {
		t.Fatalf("réglages non remis à zéro : %+v", cfg)
	}
	if _, ok := app.store.Get("perso"); !ok {
		t.Fatal("raccourci perdu alors qu'on le gardait")
	}
	ev := strings.Join(p.EventsCopy(), "|")
	if !strings.Contains(ev, "démarrage auto") && !strings.Contains(ev, "envoyer vers false") {
		t.Logf("événements : %s", ev)
	}

	// Réinitialisation complète : raccourcis d'origine seulement
	rr = httptest.NewRecorder()
	app.hReset(rr, httptest.NewRequest("POST", "/api/reset", strings.NewReader(`{"keepShortcuts":false}`)))
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	if _, ok := app.store.Get("perso"); ok {
		t.Fatal("raccourci encore là")
	}
	if len(app.store.List()) == 0 {
		t.Fatal("aucun raccourci de départ")
	}
	// et l'assistant revient au prochain lancement
	s2, _ := OpenStore(app.store.dir)
	if s2.Config().Onboarded {
		t.Fatal("assistant marqué comme fait")
	}
}

func TestIdentifiersAreRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		tp, tk := randomTopic(), randomHex(12)
		if seen[tp] || seen[tk] || len(tp) != len("declic-")+16 || len(tk) != 24 {
			t.Fatal("identifiant en double ou mal formé", tp, tk)
		}
		seen[tp], seen[tk] = true, true
	}
	// toutes les lettres de l'alphabet du sujet sont utilisées (pas seulement 16)
	letters := map[rune]bool{}
	for k := range seen {
		if strings.HasPrefix(k, "declic-") {
			for _, r := range k[7:] {
				letters[r] = true
			}
		}
	}
	if len(letters) < 31 {
		t.Fatal("alphabet réduit :", len(letters))
	}
}
