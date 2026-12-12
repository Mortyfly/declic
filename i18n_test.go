package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDictionaryLoads(t *testing.T) {
	b, err := webFS.ReadFile("web/i18n/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal("en.json invalide :", err)
	}
	if len(m) < 1500 {
		t.Fatalf("dictionnaire trop petit : %d", len(m))
	}
	for k, v := range m {
		if strings.TrimSpace(v) == "" {
			t.Errorf("traduction vide pour %q", k)
		}
		if strings.Count(v, "{}") > strings.Count(k, "{}") {
			t.Errorf("plus de {} dans la traduction que dans la clé : %q", k)
		}
	}
}

func TestTranslate(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Téléchargements rangés", "Downloads tidied up"},
		{"Raccourci introuvable : abc", "Shortcut not found: abc"},
		{"3 fichiers rangés", "3 files tidied up"},
		{"1 fichier envoyé au téléphone", "1 file sent to the phone"},
		{"Version 1.2.0 : Réglages › Mises à jour, un clic pour l'installer.", "Version 1.2.0: Settings › Updates, one click to install it."},
		{"texte inconnu de l'utilisateur", "texte inconnu de l'utilisateur"},
		{"  Favoris ", "  Favorites "},
	}
	for _, c := range cases {
		if got := TL("en", c.in); got != c.want {
			t.Errorf("TL(%q) = %q, attendu %q", c.in, got, c.want)
		}
	}
	if got := TL("fr", "Favoris"); got != "Favoris" {
		t.Errorf("le français doit rester tel quel : %q", got)
	}
	// Un format Go garde ses verbes.
	if got := TL("en", "%s : %s, %s. Aujourd'hui de %s à %s, risque de pluie %s %%."); !strings.Contains(got, "chance of rain %s %%") {
		t.Errorf("format météo : %q", got)
	}
}

func TestLangHelpers(t *testing.T) {
	if normLang("en_US.UTF-8") != "en" || normLang("fr-FR") != "fr" || normLang("de") != "" {
		t.Error("normLang")
	}
	if acceptLang("de-DE,en;q=0.8") != "en" || acceptLang("fr-CH,fr;q=0.9") != "fr" || acceptLang("ja") != "en" {
		t.Error("acceptLang")
	}
}

func TestLocalCatalogEnglish(t *testing.T) {
	setLang("en")
	defer setLang("fr")
	found := false
	for _, d := range localCatalog() {
		for _, f := range d.Fields {
			if strings.Contains(f.Default, "{{résultat}}") || strings.Contains(f.Default, "{{entrée}}") {
				t.Fatalf("variable française dans %s.%s : %q", d.Type, f.Key, f.Default)
			}
			if f.Default == "{{result}}" {
				found = true
			}
		}
	}
	if !found {
		t.Error("aucun {{result}} dans le catalogue anglais")
	}
	// Le catalogue d'origine n'est pas modifié.
	for _, d := range catalog {
		for _, f := range d.Fields {
			if f.Default == "{{result}}" {
				t.Fatal("catalogue d'origine modifié")
			}
		}
	}
	rc := &runCtx{result: "R", input: "I", vars: map[string]string{"element": "E", "indice": "2"}}
	if got := rc.expand("{{result}}/{{input}}/{{item}}/{{index}}"); got != "R/I/E/2" {
		t.Errorf("alias de variables : %q", got)
	}
}
