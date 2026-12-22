package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Le grand widget Média : liste d'attente, avance dans le morceau, lecture
// aléatoire, répétition, et morceaux entendus.
//
// Windows ne donne la liste d'attente d'aucun lecteur. Cider la donne par sa
// télécommande locale ; pour les autres, il reste les morceaux déjà entendus.

var ciderAPI = "http://127.0.0.1:10767/api/v1/playback/"

var ciderHTTP = http.Client{Timeout: 400 * time.Millisecond}

// La liste d'attente est lourde (100 morceaux complets) : plus de temps.
var ciderSlow = http.Client{Timeout: 3 * time.Second}

type queueItem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Artist  string `json:"artist,omitempty"`
	Ms      int64  `json:"ms,omitempty"`
	Art     string `json:"art,omitempty"`
	Current bool   `json:"current,omitempty"`
	pos     int    // place chez Cider, à partir de 1
}

var errNoQueue = errors.New("pas de liste d'attente")

// ciderQueue : le morceau en cours et la suite (les morceaux passés restent
// dans la liste de Cider, pas dans celle-ci).
func ciderQueue() ([]queueItem, error) {
	var now struct {
		Info struct {
			Play struct {
				ID string `json:"id"`
			} `json:"playParams"`
		} `json:"info"`
	}
	r, err := ciderSlow.Get(ciderAPI + "now-playing")
	if err != nil {
		return nil, errNoQueue
	}
	_ = json.NewDecoder(r.Body).Decode(&now)
	r.Body.Close()
	if r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden {
		return nil, errors.New(T("Cider demande un jeton : dans ses réglages, Connectivité, autoriser l'accès sans jeton."))
	}
	if r, err = ciderSlow.Get(ciderAPI + "queue"); err != nil {
		return nil, errNoQueue
	}
	defer r.Body.Close()
	var raw []struct {
		ID   string `json:"id"`
		Attr struct {
			Name   string `json:"name"`
			Artist string `json:"artistName"`
			Ms     int64  `json:"durationInMillis"`
			Art    struct {
				URL string `json:"url"`
			} `json:"artwork"`
		} `json:"attributes"`
		State struct {
			Current int `json:"current"`
		} `json:"_state"`
	}
	if json.NewDecoder(r.Body).Decode(&raw) != nil {
		return nil, errNoQueue
	}
	// Plusieurs morceaux peuvent se dire « en cours » : celui qui joue
	// vraiment tranche, puis le dernier marqué.
	cur := -1
	for i, x := range raw {
		if x.State.Current == 2 && (cur < 0 || x.ID == now.Info.Play.ID || raw[cur].ID != now.Info.Play.ID) {
			cur = i
		}
	}
	if cur < 0 || raw[cur].ID != now.Info.Play.ID {
		for i, x := range raw {
			if x.ID != "" && x.ID == now.Info.Play.ID {
				cur = i
				break
			}
		}
	}
	out := []queueItem{}
	for i := max(cur, 0); i < len(raw) && len(out) < 60; i++ {
		x := raw[i]
		art := strings.NewReplacer("{w}", "96", "{h}", "96").Replace(x.Attr.Art.URL)
		if !strings.HasPrefix(art, "https://") {
			art = ""
		}
		out = append(out, queueItem{ID: x.ID, Title: x.Attr.Name, Artist: x.Attr.Artist, Ms: x.Attr.Ms, Art: art, Current: i == cur, pos: i + 1})
	}
	return out, nil
}

func ciderPost(path string, body any) error {
	b, _ := json.Marshal(body)
	r, err := ciderSlow.Post(ciderAPI+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return errors.New(T("Cider ne répond pas"))
	}
	r.Body.Close()
	if r.StatusCode >= 300 {
		return errors.New(T("Cider a refusé la commande"))
	}
	return nil
}

// ciderQueueOp : « play » passe au morceau choisi, « next » le met juste après,
// « remove » le retire. La place est relue ici : la liste a pu bouger depuis
// l'affichage, et un autre morceau ne doit pas partir à sa place.
func ciderQueueOp(op, id string, at int) error {
	list, err := ciderQueue()
	if err != nil {
		return err
	}
	found, cur := -1, 0
	for i, x := range list {
		if x.Current {
			cur = x.pos
			continue
		}
		if x.ID == id && (found < 0 || apart(i, at) < apart(found, at)) {
			found = i
		}
	}
	if found < 0 {
		return errors.New(T("Ce morceau n'est plus dans la liste."))
	}
	pos := list[found].pos
	switch op {
	case "remove":
		return ciderPost("queue/remove-by-index", map[string]int{"index": pos})
	case "next", "play":
		if pos != cur+1 {
			if err := ciderPost("queue/move-to-position", map[string]any{"startIndex": pos, "destinationIndex": cur + 1}); err != nil {
				return err
			}
		}
		if op == "play" {
			return ciderPost("next", map[string]any{})
		}
		return nil
	}
	return errors.New(T("commande inconnue"))
}

func apart(a, b int) int { return max(a-b, b-a) }

// ---------------------------------------------------------------- entendus

type heardTrack struct {
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	App    string `json:"app,omitempty"`
	At     int64  `json:"at"`
}

// heardList : les derniers morceaux vus par les widgets, en mémoire seulement
// (oubliés à la fermeture de Declic).
type heardList struct {
	mu   sync.Mutex
	list []heardTrack
}

var heard heardList

func (h *heardList) note(m MediaInfo) {
	if !m.Playing || !m.Music || m.Title == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.list) > 0 && h.list[0].Title == m.Title && h.list[0].Artist == m.Artist {
		return
	}
	h.list = append([]heardTrack{{m.Title, m.Artist, m.App, time.Now().UnixMilli()}}, h.list...)
	h.list = h.list[:min(len(h.list), 30)]
}

func (h *heardList) all() []heardTrack {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]heardTrack{}, h.list...)
}

// queueKeeper garde la dernière liste d'attente lue. Entre deux morceaux,
// Cider se tait ou se déclare vide un instant : la liste reste affichée.
type queueKeeper struct {
	mu   sync.Mutex
	list []queueItem
	at   time.Time
}

const queueKeep = 30 * time.Second

var lastQueue queueKeeper

func (k *queueKeeper) read(m MediaInfo, fetch func() ([]queueItem, error)) ([]queueItem, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	fresh := len(k.list) > 0 && time.Since(k.at) < queueKeep
	if !isCider(m.App) && (!fresh || m.Playing) { // un autre lecteur joue, ou rien depuis un moment
		k.list = nil
		return nil, errNoQueue
	}
	q, err := fetch()
	if len(q) > 0 {
		k.list, k.at = q, time.Now()
		return q, nil
	}
	if fresh {
		return k.list, nil
	}
	return nil, err
}

func mediaQueueRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/media/queue", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"heard": heard.all()}
		m, _ := mediaNow()
		if m.web != "" {
			if q, ops := web.queue(m.web); len(q) > 0 {
				out["queue"], out["ops"] = q, ops
			}
			writeJSON(w, 200, out)
			return
		}
		q, err := lastQueue.read(m, ciderQueue)
		if len(q) > 0 {
			out["queue"] = q
		} else if err != nil && err != errNoQueue {
			out["why"] = err.Error()
		} else if m.Title != "" && isBrowserApp(m.App) && !webReady() {
			out["why"] = T("Pour la liste d'attente d'un lecteur du navigateur : Réglages › Fonctionnalités › Extension de navigateur.")
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("POST /api/media/queue", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Op string `json:"op"`
			ID string `json:"id"`
			At int    `json:"at"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		var err error
		if m, _ := mediaNow(); m.web != "" {
			err = webQueueOp(m, body.Op, body.ID)
		} else {
			err = ciderQueueOp(body.Op, body.ID, body.At)
		}
		if err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// Avancer dans le morceau, lecture aléatoire, répétition.
	api.HandleFunc("POST /api/media/set", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Seek    *int64  `json:"seek"`
			Shuffle *bool   `json:"shuffle"`
			Repeat  *string `json:"repeat"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		ok := true
		m, _ := mediaNow()
		if body.Seek != nil {
			ms := max(0, *body.Seek)
			// Cider ne sait pas avancer par Windows : sa télécommande d'abord.
			if done, k := webSet(m, webCmd{Op: "seek", Ms: ms}); done {
				ok = k
			} else if !isCider(m.App) || ciderPost("seek", map[string]float64{"position": float64(ms) / 1000}) != nil {
				ok = plat.MediaControl("seek:" + strconv.FormatInt(ms, 10))
			}
		}
		if body.Shuffle != nil {
			if done, k := webSet(m, webCmd{Op: "shuffle", On: *body.Shuffle}); done {
				ok = k && ok
			} else {
				ok = plat.MediaControl("shuffle:"+map[bool]string{true: "1", false: "0"}[*body.Shuffle]) && ok
			}
		}
		if body.Repeat != nil {
			switch *body.Repeat {
			case "off", "one", "all":
				if done, k := webSet(m, webCmd{Op: "repeat", Mode: *body.Repeat}); done {
					ok = k && ok
				} else {
					ok = plat.MediaControl("repeat:"+*body.Repeat) && ok
				}
			default:
				writeErr(w, 400, T("commande inconnue"))
				return
			}
		}
		if !ok {
			writeErr(w, 409, T("Ce lecteur n'accepte pas cette commande."))
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
