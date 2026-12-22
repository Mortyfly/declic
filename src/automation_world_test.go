package main

import (
	"testing"
	"time"
)

func TestSunTime(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		paris = time.FixedZone("CET", 3600)
	}
	near := func(got time.Time, h, m int) bool {
		want := time.Date(got.Year(), got.Month(), got.Day(), h, m, 0, 0, got.Location())
		return got.Sub(want).Abs() <= 4*time.Minute
	}
	// Paris, 21/12/2026 : 8 h 41 et 16 h 56.
	d := time.Date(2026, 12, 21, 23, 30, 0, 0, paris)
	rise, _ := sunTime(d, 48.8566, 2.3522, true)
	set, _ := sunTime(d, 48.8566, 2.3522, false)
	if !near(rise, 8, 41) || !near(set, 16, 56) || set.Day() != 21 {
		t.Errorf("Paris : %s %s", rise, set)
	}
	// Sydney : le jour local, pas celui de Greenwich.
	syd := time.FixedZone("AEDT", 11*3600)
	set, _ = sunTime(time.Date(2026, 12, 21, 1, 0, 0, 0, syd), -33.87, 151.21, false)
	if !near(set, 20, 5) || set.Day() != 21 {
		t.Errorf("Sydney : %s", set)
	}
	if _, ok := sunTime(d, 69.65, 18.96, false); ok {
		t.Error("Tromsø : nuit polaire en décembre")
	}
}

func TestPageText(t *testing.T) {
	a := pageText(`<html><head><title>x</title></head><body><script>var a=1</script><p>Prix : <b>12&nbsp;€</b></p><div>Vu 45 fois</div></body>`)
	if a != "Prix : 12 €\nVu 45 fois" {
		t.Fatalf("%q", a)
	}
	if p, ok := pageWatch(a, "prix"); !ok || p != "Prix : 12 €" {
		t.Errorf("%q %v", p, ok)
	}
}

func TestPadCornerHold(t *testing.T) {
	if padCombo("Back + A") != "a+back" || padCombo("a+back+a") != "a+back" || padCombo("zz") != "" {
		t.Error("combinaison")
	}
	if cornerOf(0, 0, 0, 0, 1920, 1080) != "top_left" || cornerOf(1919, 1079, 0, 0, 1920, 1080) != "bottom_right" || cornerOf(900, 0, 0, 0, 1920, 1080) != "" {
		t.Error("coin")
	}
	var h holdOnce
	t0 := time.Unix(100, 0)
	n := 0
	for i := range 20 {
		if h.step("a", t0.Add(time.Duration(i)*100*time.Millisecond), 250*time.Millisecond) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("tenue : %d fois", n)
	}
}
