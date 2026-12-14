package main

import "testing"

func TestFuzzyWord(t *testing.T) {
	cases := []struct {
		name, w string
		want    bool
	}{
		{"itco", "itoc", true}, // deux lettres inversées
		{"rapport itco 2024.pdf", "itoc", true},
		{"visual studio code", "vscd", true}, // lettres dans l'ordre, par morceaux
		{"vs code", "vscd", true},
		{"photoshop", "photshop", true},   // une lettre en moins
		{"photoshop", "phottoshop", true}, // une lettre en trop
		{"telegram", "telegrma", true},
		{"documents administratifs", "adminstratif", true}, // 8+ lettres : 1 faute
		{"invitation-decembre", "itoc", false},             // lettres trop éparpillées
		{"musique", "itoc", false},
		{"checktypednilinterface", "cdier", false}, // lettres éparpillées dans un long mot
		{"abc", "abd", false},                      // moins de 4 lettres : pas de faute tolérée
		{"steam", "stema", true},
		{"tioc", "itoc", true},                       // deux premières lettres inversées
		{"bitco", "itoc", false},                     // pas au début d'un mot
		{"xtco", "itoc", false},                      // première lettre fausse et une autre faute : trop de bruit
		{"impot sur les revenus.pdf", "umpot", true}, // première lettre fausse, reste exact
		{"declaration impots 2025", "umpot", true},
		{"compot", "umpot", false}, // pas au début d'un mot
	}
	for _, c := range cases {
		got := fuzzyWord(c.name, charMask(c.name), c.w) > 0
		if got != c.want {
			t.Errorf("fuzzyWord(%q, %q) = %v, attendu %v", c.name, c.w, got, c.want)
		}
	}
}

func TestFuzzyAfterExact(t *testing.T) {
	exact := fileMatch("itoc.txt", []string{"itoc"}, "")
	approx := fileMatch("itco.txt", []string{"itoc"}, "")
	if approx <= 0 || exact <= approx {
		t.Fatalf("exact %.1f doit passer avant approché %.1f (> 0)", exact, approx)
	}
	if s := textMatch("Telegram", "", []string{"telegrma"}); s <= 0 {
		t.Fatalf("appli avec faute de frappe introuvable")
	}
	if s := textMatch("Telegram", "", []string{"tele"}); s <= textMatch("Telegram", "", []string{"telgera"}) {
		t.Fatalf("le début exact doit passer avant la faute de frappe")
	}
}

func BenchmarkFuzzyMiss(b *testing.B) {
	name := "compte-rendu reunion projet 2024 version finale.docx"
	m := charMask(name)
	for i := 0; i < b.N; i++ {
		fileMatch(name, []string{"itoc"}, "")
		_ = m
	}
}
