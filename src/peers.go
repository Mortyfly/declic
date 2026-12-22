package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Plusieurs PC : les Declic d'un même réseau se signalent les uns aux autres
// (petit message UDP, sans jeton), pour que la télécommande propose « Ajouter
// ce PC ». L'accès se donne ensuite sur le PC lui-même (code + « Autoriser »).

const peerPort = 8789

type peer struct {
	PCID  string `json:"pcId"`
	Name  string `json:"name"`
	Local string `json:"local"`
	IP    string `json:"ip"`
	Port  int    `json:"port"`
	seen  time.Time
}

type peerBeacon struct {
	App   string `json:"app"`
	Probe bool   `json:"probe,omitempty"`
	PCID  string `json:"pcId"`
	Name  string `json:"name"`
	Local string `json:"local"`
	Port  int    `json:"port"`
}

type peerList struct {
	mu    sync.Mutex
	peers map[string]*peer
	conn  *net.UDPConn
}

var peers = &peerList{peers: map[string]*peer{}}

func (a *App) beacon(probe bool) []byte {
	cfg := a.store.Config()
	b, _ := json.Marshal(peerBeacon{App: "declic", Probe: probe, PCID: cfg.PCID, Name: a.pcName(), Local: localName(), Port: cfg.BridgePort})
	return b
}

// broadcastAddrs : adresse de diffusion de chaque réseau local du PC.
func broadcastAddrs() []*net.UDPAddr {
	out := []*net.UDPAddr{{IP: net.IPv4bcast, Port: peerPort}}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			ip, m := ipn.IP.To4(), ipn.Mask
			if len(m) == 16 {
				m = m[12:]
			}
			bc := make(net.IP, 4)
			for i := range bc {
				bc[i] = ip[i] | ^m[i]
			}
			out = append(out, &net.UDPAddr{IP: bc, Port: peerPort})
		}
	}
	return out
}

// startPeers écoute les autres Declic et se signale toutes les 30 secondes.
func (a *App) startPeers() {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: peerPort})
	if err != nil {
		logf("autres PC : écoute impossible (%v)", err)
		return
	}
	peers.mu.Lock()
	peers.conn = c
	peers.mu.Unlock()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				time.Sleep(time.Second)
				continue
			}
			if !localPeer(from.String()) {
				continue
			}
			var m peerBeacon
			if json.Unmarshal(buf[:n], &m) != nil || m.App != "declic" || m.PCID == "" || m.PCID == a.store.Config().PCID {
				continue
			}
			peers.mu.Lock()
			if _, known := peers.peers[m.PCID]; !known && len(peers.peers) >= 64 {
				peers.mu.Unlock() // des annonces à la chaîne ne remplissent pas la mémoire
				continue
			}
			peers.peers[m.PCID] = &peer{PCID: m.PCID, Name: preview(m.Name, 60), Local: m.Local, IP: from.IP.String(), Port: m.Port, seen: time.Now()}
			peers.mu.Unlock()
			if m.Probe && a.store.Config().BridgeOn() {
				_, _ = c.WriteToUDP(a.beacon(false), from)
			}
		}
	}()
	go func() {
		for {
			if a.store.Config().BridgeOn() {
				a.announce(false)
			}
			time.Sleep(30 * time.Second)
		}
	}()
}

func (a *App) announce(probe bool) {
	peers.mu.Lock()
	c := peers.conn
	peers.mu.Unlock()
	if c == nil {
		return
	}
	msg := a.beacon(probe)
	for _, d := range broadcastAddrs() {
		_, _ = c.WriteToUDP(msg, d)
	}
}

// Peers : les autres Declic vus récemment (une recherche rafraîchit la liste).
func (a *App) Peers(wait time.Duration) []peer {
	if wait > 0 {
		a.announce(true)
		time.Sleep(wait)
	}
	peers.mu.Lock()
	defer peers.mu.Unlock()
	out := []peer{}
	for id, p := range peers.peers {
		if time.Since(p.seen) > 2*time.Minute {
			delete(peers.peers, id)
			continue
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// ---------------------------------------------------------------------------
// Appairage : un téléphone demande l'accès ; le PC affiche un code et
// « Autoriser » ; le jeton n'est donné qu'une fois, après accord.

type pairing struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Device  string `json:"device"`
	State   string `json:"state"` // pending, ok, refused
	expires time.Time
	given   bool
}

type pairings struct {
	mu   sync.Mutex
	list map[string]*pairing
	asks []time.Time // demandes de la dernière minute, tous appareils confondus
}

// allow : quelques demandes par minute au plus. Chacune ouvre une fenêtre sur
// le PC : un appareil du réseau ne doit pas pouvoir en faire surgir sans fin.
// À appeler verrou pris.
func (p *pairings) allow(now time.Time) bool {
	keep := p.asks[:0]
	for _, t := range p.asks {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	p.asks = keep
	if len(p.asks) >= 5 {
		return false
	}
	p.asks = append(p.asks, now)
	return true
}

var pairs = &pairings{list: map[string]*pairing{}}

func (p *pairings) get(id string) (*pairing, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.list[id]
	if ok && time.Now().After(v.expires) {
		return nil, false
	}
	return v, ok
}

func pairCode() string {
	b := randomHex(4)
	var n uint32
	fmt.Sscanf(b, "%x", &n)
	return fmt.Sprintf("%04d", n%10000)
}

// lanOrigin : la demande vient d'une page Declic du réseau local (télécommande
// d'un autre PC), pas d'un site web ouvert sur le téléphone.
func lanOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // pas un navigateur, ou même origine
	}
	u, err := url.Parse(o)
	if err != nil || u.Scheme != "http" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".ts.net") || (h != "" && !strings.ContainsAny(h, ".:")) {
		return true // nom du PC, avec ou sans « .local », ou nom Tailscale
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || localPeer(net.JoinHostPort(h, "1")))
}

// Routes du pont (sans jeton : c'est justement pour l'obtenir).
func (b *Bridge) pairRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /pair", func(w http.ResponseWriter, r *http.Request) {
		if !lanOrigin(r) {
			http.Error(w, "Demande refusée : elle ne vient pas de Declic.", http.StatusForbidden)
			return
		}
		var body struct{ Device string }
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		pairs.mu.Lock()
		if !pairs.allow(time.Now()) {
			pairs.mu.Unlock()
			http.Error(w, "Trop de demandes : réessayer dans une minute.", http.StatusTooManyRequests)
			return
		}
		// Une nouvelle demande remplace celle en attente (téléphone qui réessaie).
		for k, v := range pairs.list {
			if v.State == "pending" || time.Now().After(v.expires) {
				delete(pairs.list, k)
			}
		}
		dev := preview(strings.TrimSpace(body.Device), 40)
		if dev == "" {
			dev = "Un téléphone"
		}
		p := &pairing{ID: randomHex(16), Code: pairCode(), Device: dev, State: "pending", expires: time.Now().Add(2 * time.Minute)}
		pairs.list[p.ID] = p
		pairs.mu.Unlock()
		b.event(r, "pair", dev)
		logf("demande d'accès d'un téléphone (%s), code %s", dev, p.Code)
		plat.ShowPopup(b.app.editorURL() + "pair?id=" + p.ID)
		writeJSON(w, 200, map[string]string{"id": p.ID, "code": p.Code})
	})
	mux.HandleFunc("GET /pair/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !lanOrigin(r) {
			http.Error(w, "Demande refusée.", http.StatusForbidden)
			return
		}
		p, ok := pairs.get(r.PathValue("id"))
		if !ok {
			writeJSON(w, 200, map[string]string{"state": "expired"})
			return
		}
		pairs.mu.Lock()
		defer pairs.mu.Unlock()
		out := map[string]string{"state": p.State}
		if p.State == "ok" && !p.given {
			cfg := b.app.store.Config()
			out["token"] = cfg.Token
			out["pcId"] = cfg.PCID
			out["name"] = b.app.pcName()
			p.given = true
			p.expires = time.Now() // à usage unique
		}
		writeJSON(w, 200, out)
	})
}

// Routes de l'éditeur : la fenêtre « Autoriser ce téléphone ? ».
func (a *App) pairEditorRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/pair/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := pairs.get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Demande expirée")
			return
		}
		writeJSON(w, 200, map[string]string{"code": p.Code, "device": p.Device, "state": p.State, "pc": a.pcName()})
	})
	api.HandleFunc("POST /api/pair/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Accept bool }
		_ = readJSON(r, &body)
		p, ok := pairs.get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Demande expirée")
			return
		}
		pairs.mu.Lock()
		if body.Accept {
			p.State = "ok"
			p.expires = time.Now().Add(time.Minute)
		} else {
			p.State = "refused"
		}
		pairs.mu.Unlock()
		logf("demande d'accès %s : %s", p.Device, p.State)
		writeJSON(w, 200, map[string]string{"state": p.State})
	})
	api.HandleFunc("GET /api/peers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.Peers(0))
	})
}
