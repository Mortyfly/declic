package main

import (
	"regexp"
	"testing"
)

// Les scripts de l'éditeur partagent le même espace de noms : une fonction
// définie deux fois remplace la première sans erreur (la carte « Dernière
// exécution » avait disparu ainsi).
func TestEditorFunctionsDefinedOnce(t *testing.T) {
	seen := map[string]string{}
	scripts := regexp.MustCompile(`src="/static/([a-z0-9-]+\.js)`).FindAllStringSubmatch(readWeb("editor.html"), -1)
	if len(scripts) < 10 {
		t.Fatalf("scripts de l'éditeur introuvables : %v", scripts)
	}
	for _, s := range scripts {
		for _, m := range regexp.MustCompile(`(?m)^(?:async )?function (\w+)`).FindAllStringSubmatch(readWeb(s[1]), -1) {
			if other := seen[m[1]]; other != "" {
				t.Errorf("%s() définie dans %s et dans %s", m[1], other, s[1])
			}
			seen[m[1]] = s[1]
		}
	}
}
