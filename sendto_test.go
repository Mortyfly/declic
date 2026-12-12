//go:build !windows

package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sans choix explicite, l'entrée « Envoyer vers » revient (assistant relancé
// avant la 0.13.4) ; un choix explicite est respecté.
func TestSendToDefault(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"sendTo":false,"onboarded":true}`), 0o644)
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Config().SendTo {
		t.Fatal("sans choix explicite, Envoyer vers doit être actif")
	}
	app := &App{store: s, engine: NewEngine(s)}
	plat = &otherPlatform{}
	app.bridge = &Bridge{app: app}
	rr := httptest.NewRecorder()
	app.hConfig(rr, httptest.NewRequest("PUT", "/api/config", strings.NewReader(`{"sendTo":false}`)))
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body.String())
	}
	s2, _ := OpenStore(dir)
	if c := s2.Config(); c.SendTo || !c.SendToChosen {
		t.Fatalf("choix explicite perdu : %+v", c.SendTo)
	}
}
