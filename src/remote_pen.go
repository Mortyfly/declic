package main

import (
	"errors"
	"math"
	"net/http"
	"runtime"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Dessiner sur le PC depuis la tablette : un stylet (Apple Pencil, S Pen…) ou
// un doigt posé sur la page devient un stylet Windows, avec sa pression et son
// inclinaison. Paint, Word, OneNote, Krita, Photoshop… le reçoivent comme une
// tablette graphique ; une appli qui ne connaît pas le stylet reçoit une souris.
//
// La page envoie des positions de 0 à 1 dans sa feuille ; le PC les place sur
// l'écran entier ou sur la fenêtre au premier plan.

// PenArea : la zone de l'écran où tombe la feuille, en pixels.
type PenArea struct {
	X, Y, W, H int
	Name       string
}

// PenInput : une position du stylet, en pixels de l'écran.
type PenInput struct {
	X, Y         int
	Pressure     int // 0 à 1024
	TiltX, TiltY int // degrés
	Near         bool
	Touch        bool
	Eraser       bool
}

const (
	penHover   = 0
	penContact = 1
	penAway    = 2
)

// penPoint : [x, y, pression, inclinaison x, inclinaison y, état, gomme]
type penPoint [7]float64

type penBatch struct {
	window bool
	pts    []penPoint
}

type penPad struct {
	mu   sync.Mutex
	ch   chan penBatch // nil : personne ne dessine
	last error
}

var pen penPad

const (
	penKeep   = 50 * time.Millisecond // Windows lâche un stylet qui se tait
	penSilent = 4 * time.Second       // réseau perdu, tablette verrouillée : le trait est levé
	penIdle   = 30 * time.Second
)

// send : les points d'une page, dans l'ordre.
func (p *penPad) send(b penBatch) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ch == nil {
		p.ch, p.last = make(chan penBatch, 64), nil
		ch := p.ch
		safeGo("stylet", func() {
			defer func() {
				p.mu.Lock()
				if p.ch == ch {
					p.ch = nil
				}
				p.mu.Unlock()
			}()
			p.run(ch)
		})
	}
	err := p.last
	p.last = nil
	select {
	case p.ch <- b:
	default: // le PC ne suit plus : mieux vaut perdre des points que du temps
	}
	return err
}

func (p *penPad) run(ch chan penBatch) {
	runtime.LockOSThread() // Windows attache le stylet à son fil
	defer runtime.UnlockOSThread()
	var s penState
	tick := time.NewTicker(penKeep)
	defer tick.Stop()
	defer plat.PenClose()
	for {
		var err error
		select {
		case b := <-ch:
			err = s.play(b, len(ch) == 0)
		case <-tick.C:
			quiet := time.Since(s.at)
			switch {
			case s.now.Near && (quiet > penSilent || !s.now.Touch && quiet > time.Second):
				err = s.leave()
			case s.now.Near && time.Since(s.sent) >= penKeep:
				err = s.put(s.now)
			}
			if quiet > penIdle {
				p.mu.Lock()
				if len(ch) == 0 {
					p.ch = nil
					p.mu.Unlock()
					return
				}
				p.mu.Unlock()
			}
		}
		if err != nil {
			p.mu.Lock()
			p.last = err
			p.mu.Unlock()
		}
	}
}

// penState : ce que Windows croit du stylet.
type penState struct {
	now      PenInput
	area     PenArea
	at, sent time.Time
}

func (s *penState) put(in PenInput) error {
	s.now, s.sent = in, time.Now()
	return plat.PenInject(in)
}

func (s *penState) leave() error {
	var err error
	if s.now.Touch {
		up := s.now
		up.Touch, up.Pressure = false, 0
		err = s.put(up)
	}
	if s.now.Near {
		out := s.now
		out.Near = false
		if e := s.put(out); e != nil {
			err = e
		}
	}
	return err
}

func (s *penState) play(b penBatch, spread bool) error {
	s.at = time.Now()
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if !s.now.Touch { // la zone ne bouge pas pendant un trait
		if a, err := plat.PenTarget(b.window); err == nil {
			s.area = a
		} else {
			return err
		}
	}
	for i, q := range b.pts {
		if q[5] == penAway {
			keep(s.leave())
			continue
		}
		in := PenInput{Near: true, Touch: q[5] == penContact, Eraser: q[6] != 0,
			X:     s.area.X + int(math.Round(q[0]*float64(s.area.W-1))),
			Y:     s.area.Y + int(math.Round(q[1]*float64(s.area.H-1))),
			TiltX: int(q[3]), TiltY: int(q[4])}
		if in.Touch {
			in.Pressure = max(1, min(1024, int(math.Round(q[2]*1024))))
		}
		if in.Touch && !s.now.Near { // le stylet s'approche avant de se poser
			near := in
			near.Touch, near.Pressure = false, 0
			keep(s.put(near))
		}
		if !in.Touch && s.now.Touch { // il se lève où il était
			up := s.now
			up.Touch, up.Pressure = false, 0
			keep(s.put(up))
		}
		keep(s.put(in))
		if spread && i < len(b.pts)-1 {
			time.Sleep(time.Millisecond) // une appli qui lit la souris voit chaque point
		}
	}
	return first
}

// checkPen refuse ce qui n'est pas une position.
func checkPen(pts []penPoint) error {
	if len(pts) == 0 || len(pts) > 400 {
		return errors.New(T("données invalides"))
	}
	for i := range pts {
		for k, v := range pts[i] {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return errors.New(T("données invalides"))
			}
			switch k {
			case 0, 1, 2:
				pts[i][k] = max(0, min(1, v))
			case 3, 4:
				pts[i][k] = max(-90, min(90, v))
			case 5:
				if v != penHover && v != penContact && v != penAway {
					return errors.New(T("données invalides"))
				}
			}
		}
	}
	return nil
}

func (b *Bridge) penRoutes(api *http.ServeMux) {
	allowed := func(w http.ResponseWriter) bool {
		if b.app.store.Config().PhonePad {
			return true
		}
		writeErr(w, 403, T("le pavé tactile n'est pas autorisé sur le PC (page Téléphone)"))
		return false
	}
	// Forme de la zone visée : la feuille de la tablette prend les mêmes proportions.
	api.HandleFunc("GET /api/pen", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(w) {
			return
		}
		a, err := plat.PenTarget(r.URL.Query().Get("zone") == "window")
		if err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"w": a.W, "h": a.H, "name": a.Name})
	})
	api.HandleFunc("POST /api/pen", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(w) {
			return
		}
		var body struct {
			Zone string     `json:"zone"`
			Pts  []penPoint `json:"pts"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		if err := checkPen(body.Pts); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if err := pen.send(penBatch{body.Zone == "window", body.Pts}); err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
