package main

import "testing"

func TestBasketSpots(t *testing.T) {
	screen, work := box{0, 0, 1920, 1080}, box{0, 0, 1920, 1032} // barre des tâches en bas
	if len(basketSpots) != 12 {
		t.Fatal(len(basketSpots))
	}
	for name, l := range basketSpots {
		b := l.rect(work, 92, 22)
		if b.X0 < 0 || b.Y0 < 0 || b.X1 > 1920 || b.Y1 > 1032 || (b.X1-b.X0)*(b.Y1-b.Y0) != 92*22 {
			t.Errorf("%q hors de l'écran : %+v", name, b)
		}
		if l.touched(screen, b, 960, 540) {
			t.Errorf("%q : le milieu de l'écran ne doit rien ouvrir", name)
		}
	}
	for _, c := range []struct {
		spot string
		x, y int
		want bool
	}{
		{"left-top", 0, 0, true}, {"top-left", 0, 0, true}, {"left-top", 0, 60, true}, {"left-top", 0, 500, false},
		{"left-bottom", 0, 1079, true}, {"bottom-left", 0, 1079, true}, // le coin même, sous la barre des tâches
		{"left", 0, 516, true}, {"left", 0, 0, false}, {"left", 30, 516, false},
		{"", 1919, 516, true}, {"", 1920, 516, false}, // écran voisin
		{"right-bottom", 1919, 1079, true}, {"top-right", 1919, 0, true}, {"bottom", 960, 1079, true}, {"top", 960, 0, true},
	} {
		l := basketSpots[c.spot]
		if got := l.touched(screen, l.rect(work, 92, 22), c.x, c.y); got != c.want {
			t.Errorf("%q en %d,%d : %v", c.spot, c.x, c.y, got)
		}
	}
	if l := basketLook("n'importe quoi", "x", "mouse"); l.Edge != "right" || l.Show != "" || !l.Mouse {
		t.Errorf("%+v", l)
	}
}
