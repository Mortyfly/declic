package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// La liste d'attente de Cider : le bon morceau part, même si la liste a bougé
// et même si Cider marque deux morceaux « en cours ».
func TestCiderQueue(t *testing.T) {
	type q = map[string]any
	song := func(id string, cur int) q {
		return q{"id": id, "attributes": q{"name": "Titre " + id, "artistName": "A", "durationInMillis": 1000, "artwork": q{"url": "https://x/{w}x{h}bb.jpg"}}, "_state": q{"current": cur}}
	}
	var posts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			b, _ := io.ReadAll(r.Body)
			posts = append(posts, r.URL.Path+" "+string(b))
			return
		}
		switch r.URL.Path {
		case "/now-playing":
			_ = json.NewEncoder(w).Encode(q{"info": q{"playParams": q{"id": "b"}}})
		case "/queue":
			_ = json.NewEncoder(w).Encode([]q{song("a", 2), song("b", 2), song("c", 0), song("d", 0), song("e", 0)})
		}
	}))
	defer srv.Close()
	old := ciderAPI
	ciderAPI = srv.URL + "/"
	defer func() { ciderAPI = old }()

	list, err := ciderQueue()
	if err != nil || len(list) != 4 || !list[0].Current || list[0].ID != "b" || list[1].ID != "c" {
		t.Fatalf("liste : %+v %v", list, err)
	}
	if list[1].Art != "https://x/96x96bb.jpg" {
		t.Errorf("pochette : %s", list[1].Art)
	}
	for _, c := range []struct{ op, id, want string }{
		{"play", "c", "/next {}"}, // déjà le suivant : rien à déplacer
		{"play", "e", `/queue/move-to-position {"destinationIndex":3,"startIndex":5}|/next {}`},
		{"next", "d", `/queue/move-to-position {"destinationIndex":3,"startIndex":4}`},
		{"remove", "d", `/queue/remove-by-index {"index":4}`},
	} {
		posts = nil
		if err := ciderQueueOp(c.op, c.id, 1); err != nil {
			t.Errorf("%s %s : %v", c.op, c.id, err)
		}
		if got := strings.Join(posts, "|"); got != c.want {
			t.Errorf("%s %s : %s, voulu %s", c.op, c.id, got, c.want)
		}
	}
	posts = nil
	if ciderQueueOp("remove", "zzz", 1) == nil || len(posts) > 0 {
		t.Error("un morceau absent ne doit rien retirer")
	}
	if ciderQueueOp("remove", "b", 0) == nil || len(posts) > 0 {
		t.Error("le morceau en cours ne se retire pas")
	}
}

func TestHeardTracks(t *testing.T) {
	var h heardList
	a := MediaInfo{Playing: true, Music: true, Title: "A", Artist: "x"}
	h.note(a)
	h.note(a)
	h.note(MediaInfo{Playing: true, Title: "Une vidéo"})
	h.note(MediaInfo{Playing: true, Music: true, Title: "B"})
	if l := h.all(); len(l) != 2 || l[0].Title != "B" {
		t.Errorf("entendus : %+v", l)
	}
}
