//go:build !windows

package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWorldTriggers(t *testing.T) {
	app, p := setup(t)
	page := "<p>Prix : 12 €</p><p>Vu 1 fois</p>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/search") {
			fmt.Fprint(w, `{"results":[{"name":"Paris","latitude":48.8566,"longitude":2.3522}]}`)
			return
		}
		fmt.Fprint(w, page)
	}))
	defer srv.Close()
	old := geocodeBase
	geocodeBase = srv.URL
	defer func() { geocodeBase = old }()
	add := func(id string, tr Trigger) {
		sc := &Shortcut{ID: id, Name: id, Actions: []Action{act("text", "text", id+":{{entrée}}")}, Triggers: []Trigger{tr}}
		if err := app.store.Put(sc); err != nil {
			t.Fatal(err)
		}
	}
	add("notif", Trigger{Type: "notification", Match: "Discord", Text: "urgent"})
	add("soir", Trigger{Type: "sun", Op: "set", Match: "Paris", Level: -30})
	add("combo", Trigger{Type: "gamepad", Match: "back+a"})
	add("coin", Trigger{Type: "corner", Op: "top_right"})
	add("prix", Trigger{Type: "web_page", Match: srv.URL, Text: "prix", Level: 5})
	count := func(id string) (n int, last string) {
		time.Sleep(150 * time.Millisecond)
		for _, r := range app.engine.History() {
			if r.ShortcutID == id {
				n++
				last = r.Result
			}
		}
		return
	}
	a := NewAutomations(app)
	p.Toasts = []ToastInfo{{ID: 1, App: "Discord", Title: "urgent"}}
	a.checkToasts()
	p.Toasts = append(p.Toasts, ToastInfo{ID: 2, App: "Discord", Title: "Lou", Text: "c'est URGENT"}, ToastInfo{ID: 3, App: "Mail", Title: "urgent"}, ToastInfo{ID: 4, App: "Discord", Title: "rien"})
	a.checkToasts()
	a.checkToasts()
	if n, last := count("notif"); n != 1 || last != "notif:Lou\nc'est URGENT" {
		t.Errorf("notification : %d %q", n, last)
	}

	at, err := a.sunTrigger(Trigger{Op: "set", Match: "Paris", Level: -30}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	a.checkSun(at.Add(-5 * time.Second))
	a.checkSun(at.Add(5 * time.Second))
	a.checkSun(at.Add(15 * time.Second))
	if n, last := count("soir"); n != 1 || last != "soir:"+at.Format("15:04") {
		t.Errorf("soleil : %d %q", n, last)
	}

	var h, c holdOnce
	t0 := time.Now()
	for i := range 10 {
		a.stepPad(&h, padCombo("a+back"), t0.Add(time.Duration(i)*60*time.Millisecond))
		a.stepCorner(&c, "top_right", t0.Add(time.Duration(i)*60*time.Millisecond))
	}
	if n, _ := count("combo"); n != 1 {
		t.Errorf("manette : %d", n)
	}
	if n, _ := count("coin"); n != 1 {
		t.Errorf("coin : %d", n)
	}

	a.checkPages(t0)
	page = "<p>Prix : 12 €</p><p>Vu 2 fois</p>" // le compteur ne compte pas
	a.checkPages(t0.Add(6 * time.Minute))
	if n, _ := count("prix"); n != 0 {
		t.Error("la page a changé ailleurs")
	}
	page = "<p>Prix : 9 €</p>"
	a.checkPages(t0.Add(8 * time.Minute)) // trop tôt
	if n, _ := count("prix"); n != 0 {
		t.Error("relevé trop fréquent")
	}
	a.checkPages(t0.Add(12 * time.Minute))
	if n, last := count("prix"); n != 1 || last != "prix:Prix : 9 €" {
		t.Errorf("page : %d %q", n, last)
	}
}
