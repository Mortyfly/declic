package main

import (
	"testing"
	"time"
)

// Sur un vrai PC : l'écoute de la sortie s'ouvre et se referme sans erreur
// (qu'il y ait du son ou non), et les applis les plus gourmandes sont listées.
func TestLiveOutputAndTopApps(t *testing.T) {
	end := time.Now().Add(1200 * time.Millisecond)
	got := 0
	if err := captureOutput(func() (bool, time.Duration) { return time.Now().Before(end), 15 * time.Millisecond }, func(s []float32, rate int, _ time.Time) { got += len(s) }); err != nil {
		t.Skip("pas de sortie audio ici : ", err)
	}
	t.Log("échantillons lus :", got)
	topApps()
	time.Sleep(1300 * time.Millisecond)
	l := topApps()
	if len(l) == 0 || l[0].MB == 0 {
		t.Fatalf("applis : %+v", l)
	}
	t.Logf("%+v", l)
}
