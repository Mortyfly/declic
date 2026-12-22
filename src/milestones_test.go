package main

import "testing"

func TestMilestones(t *testing.T) {
	dir := t.TempDir()
	m := newMilestones(dir)
	for i := 0; i < 99; i++ {
		m.add()
	}
	if m.pending() != 0 {
		t.Fatal("fête avant le 100ᵉ lancement")
	}
	m.add()
	if m.pending() != 100 {
		t.Fatalf("100ᵉ lancement : %d", m.pending())
	}
	m.done(100)
	if m.pending() != 0 {
		t.Fatal("fêté deux fois")
	}
	if again := newMilestones(dir); again.N != 100 || again.Seen != 100 {
		t.Fatalf("compteur non gardé : %d %d", again.N, again.Seen)
	}
	for n, want := range map[int]int{99: 0, 499: 100, 1500: 1000, 25000: 20000} {
		if got := milestoneAt(n); got != want {
			t.Errorf("%d → %d au lieu de %d", n, got, want)
		}
	}
}
