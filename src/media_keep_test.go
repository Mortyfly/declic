package main

import (
	"testing"
	"time"
)

func TestQueueKeeper(t *testing.T) {
	var k queueKeeper
	full := func() ([]queueItem, error) { return []queueItem{{ID: "1"}, {ID: "2"}}, nil }
	none := func() ([]queueItem, error) { return nil, errNoQueue }
	cider, silent, web := MediaInfo{App: "Cider", Playing: true}, MediaInfo{}, MediaInfo{App: "Chrome", Playing: true}
	if q, _ := k.read(cider, full); len(q) != 2 {
		t.Fatal(q)
	}
	if q, _ := k.read(cider, none); len(q) != 2 {
		t.Error("Cider muet une seconde : liste perdue")
	}
	if q, _ := k.read(silent, none); len(q) != 2 {
		t.Error("entre deux morceaux : liste perdue")
	}
	if q, _ := k.read(web, full); len(q) != 0 {
		t.Error("la liste de Cider ne concerne pas une vidéo du navigateur")
	}
	_, _ = k.read(cider, full)
	k.at = time.Now().Add(-queueKeep)
	if q, _ := k.read(cider, none); len(q) != 0 {
		t.Error("liste gardée trop longtemps")
	}
}
