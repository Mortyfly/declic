package main

import "testing"

// Tailles de widget : les noms d'origine et les tailles libres « CxR »
// (1 à 12 colonnes, 1 à 4 rangées), rien d'autre.
func TestValidWidgetSize(t *testing.T) {
	for _, v := range []string{"s", "w", "b", "l", "xl", "1x1", "3x1", "6x2", "12x4", "9x3"} {
		if !validWidgetSize(v) {
			t.Errorf("%q devrait être accepté", v)
		}
	}
	for _, v := range []string{"", "m", "0x1", "13x1", "4x0", "4x5", "x2", "4x", "04x2", "4x2 ", "100x1"} {
		if validWidgetSize(v) {
			t.Errorf("%q devrait être refusé", v)
		}
	}
	got := cleanSizes(map[string]string{"w:media": "6x2", "w:perf": "20x1"}, func(string) bool { return true })
	if got["w:media"] != "6x2" || got["w:perf"] != "" {
		t.Errorf("cleanSizes = %v", got)
	}
}

// Couleur d'écran d'un widget : seulement les couleurs connues.
func TestWidgetScreenColor(t *testing.T) {
	in := []LauncherPage{{ID: "p", Name: "P", Items: []string{"w:clock", "w:obs"},
		WOpts: map[string]map[string]string{"w:clock": {"scr": "amber", "tz": "Europe/Paris"}, "w:obs": {"scr": "rose"}}}}
	out := cleanPages(in, func(string) bool { return true })
	if got := out[0].WOpts["w:clock"]; got["scr"] != "amber" || got["tz"] != "Europe/Paris" {
		t.Errorf("w:clock = %v", got)
	}
	if _, ok := out[0].WOpts["w:obs"]["scr"]; ok {
		t.Errorf("couleur inconnue gardée : %v", out[0].WOpts["w:obs"])
	}
}
