package main

import (
	"strings"
	"testing"
	"time"
)

func stepLine(l []Action) string {
	var out []string
	for _, a := range l {
		s := a.Type
		for _, k := range []string{"op", "what", "target", "name", "process", "pos", "text", "combo", "count", "seconds"} {
			if v := a.Params[k]; v != "" && !(a.Type == "comment" && k == "text") {
				s += " " + v
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, " | ")
}

func TestGestureSteps(t *testing.T) {
	t0 := time.Unix(1000, 0)
	at := func(ms int) time.Time { return t0.Add(time.Duration(ms) * time.Millisecond) }
	text := func(ms int, s string, secret bool) Gesture {
		g := Gesture{At: at(ms), Kind: "text", Proc: "notepad", Text: s, Secret: secret}
		if secret {
			g.Text = ""
		}
		return g
	}
	got := stepLine(gestureSteps([]Gesture{
		{At: at(0), Kind: "click", Op: "click", Name: "Fichier", Proc: "notepad", Target: `C:\n.exe`, New: true},
		text(100, "b", false), text(150, "x", false), text(200, "\b", false), text(250, "on", false),
		{At: at(400), Kind: "key", Combo: "ctrl+s", Proc: "notepad"},
		{At: at(500), Kind: "key", Combo: "down", Proc: "notepad"}, {At: at(550), Kind: "key", Combo: "down", Proc: "notepad"}, {At: at(600), Kind: "key", Combo: "down", Proc: "notepad"},
		{At: at(4000), Kind: "click", Op: "click", X: 5, Y: 6, Name: "Icône", Proc: "explorer"},
		{At: at(4200), Kind: "click", Op: "click", X: 6, Y: 6, Name: "Icône", Proc: "explorer"},
		{At: at(6500), Kind: "click", Op: "right", X: 9, Y: 9, Proc: "explorer"},
	}))
	want := `open C:\n.exe | wait_for app_open notepad | wait 2 | click_button Fichier notepad | type_text bon | keys ctrl+s | repeat 3 | keys down | endrepeat | ` +
		`window focus_app explorer | mouse double 5, 6 | wait 2 | mouse right 9, 9`
	if got != want {
		t.Errorf("\n%s\n%s", got, want)
	}
	// Un seul caractère douteux, et tout le texte est oublié.
	l := gestureSteps([]Gesture{text(0, "secre", false), text(100, "", true), text(200, "t", false)})
	for _, a := range l {
		for _, v := range a.Params {
			if strings.Contains(v, "secre") {
				t.Fatalf("texte secret gardé : %+v", l)
			}
		}
	}
	if !strings.Contains(stepLine(l), "comment") {
		t.Errorf("oubli non signalé : %s", stepLine(l))
	}
	for name, want := range map[string]bool{"Mot de passe": true, "Password (required)": true, "PIN": true, "Rechercher": false, "Opinion": false, "Numéro de carte": true} {
		if secretName(name) != want {
			t.Errorf("%s", name)
		}
	}
	for _, a := range l {
		if _, ok := defFor(a.Type); !ok {
			t.Errorf("étape inconnue %s", a.Type)
		}
	}
}
