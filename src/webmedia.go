package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// L'extension de navigateur (dossier extension/) : elle donne à Declic ce que
// Windows ne sait pas d'un lecteur web : la liste d'attente, une pochette nette,
// la lecture aléatoire… et FlaviBot, dont le son sort de Discord.
//
// Elle est éteinte d'office, ne parle qu'à 127.0.0.1 avec une clé à elle (qui
// n'ouvre rien d'autre dans Declic), et ne lit que les sites autorisés dans sa
// fenêtre. Ses fichiers sont dans l'exe, écrits dans le dossier de Declic.

//go:embed all:extension
var extFS embed.FS

const (
	extID    = "hfjglabgfhpfbhaapeocanlekfmoeami" // fixé par « key » dans manifest.json
	extLink  = "lien.json"
	webWait  = 25 * time.Second // une demande de commande reste ouverte ce temps-là
	webAlive = 80 * time.Second // un onglet en arrière-plan ne bouge qu'une fois par minute
	webLost  = 6 * time.Second  // liaison coupée net
	webTaken = 1500 * time.Millisecond
	webDone  = 4500 * time.Millisecond
	webQueue = 60
)

// webState : ce qui joue dans un onglet (extension/page.js).
type webState struct {
	App     string      `json:"app"`
	Title   string      `json:"title"`
	Artist  string      `json:"artist"`
	Album   string      `json:"album"`
	Art     []string    `json:"art"` // adresses de la pochette, la plus nette d'abord
	Playing bool        `json:"playing"`
	Pos     int64       `json:"pos"`
	Dur     int64       `json:"dur"`
	Seek    bool        `json:"seek"`
	Shuffle *bool       `json:"shuffle"` // absent : le lecteur n'en a pas
	Repeat  string      `json:"repeat"`
	Music   bool        `json:"music"`
	Away    bool        `json:"away"` // le son ne sort pas du navigateur (FlaviBot)
	Volume  *int        `json:"volume"`
	Queue   []queueItem `json:"queue"`
	Ops     []string    `json:"ops"`
}

type webCmd struct {
	N     int    `json:"n"`
	Op    string `json:"op"`
	ID    string `json:"id,omitempty"`
	Ms    int64  `json:"ms,omitempty"`
	On    bool   `json:"on,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Level int    `json:"level"`
	taken chan struct{}
	done  chan bool
}

type webTab struct {
	st      webState
	site    string
	at      time.Time // dernier état reçu
	seen    time.Time // dernier signe de vie
	played  time.Time // dernière fois que ça jouait
	waiting int
	cmds    chan *webCmd
	dead    chan struct{} // fermé quand l'onglet n'a plus rien : qui attend repart
	loud    int           // volume avant d'avoir coupé le son
}

type webHub struct {
	mu    sync.Mutex
	on    bool
	token string
	tabs  map[string]*webTab
	sent  map[int]*webCmd
	n     int
	shown string    // onglet montré au dernier relevé
	kept  time.Time // moment de ce relevé
	last  time.Time // dernière visite de l'extension
}

var web = webHub{tabs: map[string]*webTab{}, sent: map[int]*webCmd{}}

func (h *webHub) alive(t *webTab, now time.Time) bool {
	return t.waiting > 0 || now.Sub(t.seen) < webAlive
}

func (h *webHub) drop(id string) {
	if t := h.tabs[id]; t != nil {
		close(t.dead)
		delete(h.tabs, id)
	}
}

// setState : nil = plus rien dans cet onglet.
func (h *webHub) setState(id, site string, st *webState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	for k, t := range h.tabs {
		if !h.alive(t, now) {
			h.drop(k)
		}
	}
	if st == nil || st.Title == "" {
		h.drop(id)
		return
	}
	t := h.tabs[id]
	if t == nil {
		if len(h.tabs) >= 40 {
			return
		}
		t = &webTab{cmds: make(chan *webCmd, 4), dead: make(chan struct{})}
		h.tabs[id] = t
	}
	st.Queue = st.Queue[:min(len(st.Queue), webQueue)]
	for i := range st.Queue {
		if !webArtOK(st.Queue[i].Art) {
			st.Queue[i].Art = ""
		}
	}
	st.Art = slices.DeleteFunc(st.Art, func(u string) bool { return !webArtOK(u) })
	st.Pos, st.Dur = max(0, st.Pos), max(0, st.Dur)
	t.st, t.site, t.at, t.seen = *st, site, now, now
	if st.Playing {
		t.played = now
	}
}

// webSame : le titre donné à Windows (ou celui de l'onglet) est bien celui-ci.
func webSame(windows, page string) bool {
	w, p := plainTitle(windows), plainTitle(page)
	return p != "" && (w == p || len(p) >= 4 && strings.Contains(w, p))
}

// pick : l'onglet dont parle Windows, ou celui qui joue quand Windows ne voit
// rien jouer.
func (h *webHub) pick(m MediaInfo, now time.Time) string {
	best, score := "", 0
	for id, t := range h.tabs {
		if !h.alive(t, now) {
			continue
		}
		s := 0
		switch {
		case m.Title != "" && isBrowserApp(m.App) && !t.st.Away && webSame(m.Title, t.st.Title):
			s = 40
		case m.Playing:
			// Entre deux morceaux, Windows et la page ne disent pas la même
			// chose un instant : l'onglet montré le reste.
			if !isBrowserApp(m.App) || t.st.Away || !t.st.Playing || id != h.shown || now.Sub(h.kept) > 3*time.Second {
				continue
			}
			return id
		case t.st.Playing:
			s = 20
		case id == h.shown && now.Sub(t.played) < 10*time.Minute, m.Title == "":
			s = 10
		default:
			continue
		}
		if t.st.Playing {
			s += 5
		}
		if id == h.shown {
			s += 2
		}
		if s > score || s == score && (t.played.After(h.tabs[best].played) || t.played.Equal(h.tabs[best].played) && id < best) {
			best, score = id, s
		}
	}
	if best != "" {
		h.kept = now
	}
	return best
}

// merge complète ce que dit Windows avec ce que dit l'extension.
func (h *webHub) merge(m MediaInfo, err error) (MediaInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.on || len(h.tabs) == 0 {
		return m, err
	}
	now := time.Now()
	id := h.pick(m, now)
	h.shown = id
	if id == "" {
		return m, err
	}
	t := h.tabs[id]
	s := t.st
	out := MediaInfo{Playing: s.Playing, Title: s.Title, Artist: s.Artist, Album: s.Album, App: m.App, Site: s.App, PositionMs: s.Pos, DurationMs: s.Dur,
		Seek: s.Seek, CanShuffle: s.Shuffle != nil, Shuffle: s.Shuffle != nil && *s.Shuffle, CanRepeat: s.Repeat != "", Repeat: s.Repeat, Music: s.Music, web: id, away: s.Away}
	if s.Playing {
		t.played = now
		out.PositionMs += now.Sub(t.at).Milliseconds()
		if s.Dur > 0 {
			out.PositionMs = min(out.PositionMs, s.Dur)
		}
	}
	if s.Away || !isBrowserApp(m.App) {
		out.App = s.App
	} else if webSame(m.Title, s.Title) {
		out.Art = m.Art
	}
	if len(s.Art) > 0 {
		out.Art = webArtID(s.Art)
	}
	return out, nil
}

// mediaNow : ce qui joue, d'après Windows et l'extension de navigateur.
func mediaNow() (MediaInfo, error) {
	m, err := plat.MediaNow()
	return web.merge(m, err)
}

// mediaPlaying : pour les conditions et les boutons à états.
func mediaPlaying() (bool, error) {
	on, err := plat.MediaPlaying()
	if on {
		return on, err
	}
	web.mu.Lock()
	defer web.mu.Unlock()
	now := time.Now()
	for _, t := range web.tabs {
		if web.on && t.st.Away && t.st.Playing && web.alive(t, now) {
			return true, nil
		}
	}
	return on, err
}

// webReady : l'extension est installée et s'est déjà présentée.
func webReady() bool {
	web.mu.Lock()
	defer web.mu.Unlock()
	return web.on && !web.last.IsZero()
}

func (h *webHub) queue(id string) ([]queueItem, []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if t := h.tabs[id]; t != nil {
		return slices.Clone(t.st.Queue), append([]string{}, t.st.Ops...)
	}
	return nil, nil
}

var (
	errWebGone    = errors.New("onglet injoignable")
	errWebRefused = errors.New("commande refusée")
)

// run envoie une commande à l'onglet et attend sa réponse. errWebGone : rien
// n'est parti, la commande peut passer par ailleurs sans être faite deux fois.
func (h *webHub) run(id string, c webCmd) error {
	h.mu.Lock()
	t := h.tabs[id]
	if !h.on || t == nil {
		h.mu.Unlock()
		return errWebGone
	}
	h.n++
	cmd := &c
	cmd.N, cmd.taken, cmd.done = h.n, make(chan struct{}), make(chan bool, 1)
	select {
	case t.cmds <- cmd:
	default:
		h.mu.Unlock()
		return errWebGone
	}
	h.sent[cmd.N] = cmd
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.sent, cmd.N); h.mu.Unlock() }()
	select {
	case <-cmd.taken:
	case <-time.After(webTaken):
		h.mu.Lock()
		_, still := h.sent[cmd.N]
		delete(h.sent, cmd.N) // next ne la donnera plus
		h.mu.Unlock()
		if still && !closed(cmd.taken) {
			return errWebGone
		}
	}
	select {
	case ok := <-cmd.done:
		if ok {
			return nil
		}
	case <-time.After(webDone):
	}
	return errWebRefused
}

func closed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// next : la prochaine commande pour cet onglet, nil si rien n'est venu.
func (h *webHub) next(id string, gone <-chan struct{}, wait time.Duration) *webCmd {
	h.mu.Lock()
	t := h.tabs[id]
	if t == nil {
		h.mu.Unlock()
		time.Sleep(min(wait, 300*time.Millisecond)) // l'état arrive : ne pas tourner en rond
		return nil
	}
	t.waiting++
	h.mu.Unlock()
	lost := false
	defer func() {
		h.mu.Lock()
		t.waiting--
		if t.seen = time.Now(); lost { // navigateur fermé : à oublier vite
			t.seen = t.seen.Add(webLost - webAlive)
		}
		h.mu.Unlock()
	}()
	end := time.NewTimer(wait)
	defer end.Stop()
	for {
		select {
		case c := <-t.cmds:
			h.mu.Lock()
			_, ok := h.sent[c.N]
			if ok {
				close(c.taken)
			}
			h.mu.Unlock()
			if ok {
				return c
			}
		case <-gone:
			lost = true
			return nil
		case <-t.dead:
			return nil
		case <-end.C:
			return nil
		}
	}
}

func (h *webHub) finish(n int, ok bool) {
	h.mu.Lock()
	c := h.sent[n]
	h.mu.Unlock()
	if c != nil {
		select {
		case c.done <- ok:
		default:
		}
	}
}

// mediaKey : les touches multimédias, pour le lecteur affiché.
func mediaKey(key string, repeat int) error {
	switch key {
	case "playpause", "next", "prev", "stop":
		m, _ := mediaNow()
		if m.web == "" {
			break
		}
		for i := range max(1, min(repeat, 50)) {
			err := web.run(m.web, webCmd{Op: key})
			switch {
			case err == nil:
				continue
			case m.away:
				return errors.New(T("Ce lecteur n'accepte pas cette commande."))
			}
			return plat.Media(key, max(1, repeat)-i)
		}
		return nil
	}
	return plat.Media(key, repeat)
}

// webSet : avancer, lecture aléatoire, répétition. done = l'onglet s'en charge.
func webSet(m MediaInfo, c webCmd) (done, ok bool) {
	if m.web == "" {
		return false, false
	}
	err := web.run(m.web, c)
	return err == nil || m.away, err == nil
}

func webQueueOp(m MediaInfo, op, id string) error {
	_, ops := web.queue(m.web)
	if !slices.Contains(ops, op) {
		return errors.New(T("Ce lecteur n'accepte pas cette commande."))
	}
	if op == "next" {
		op = "move"
	}
	switch err := web.run(m.web, webCmd{Op: op, ID: id}); err {
	case nil:
		return nil
	case errWebGone:
		return errors.New(T("L'onglet du lecteur ne répond pas."))
	default:
		return errors.New(T("Ce morceau n'est plus dans la liste."))
	}
}

// awayVolume : le volume d'un lecteur dont le son ne passe pas par le navigateur.
func awayVolume(m MediaInfo) playerVolume {
	web.mu.Lock()
	defer web.mu.Unlock()
	t := web.tabs[m.web]
	if t == nil || t.st.Volume == nil {
		return playerVolume{}
	}
	l := max(0, min(100, *t.st.Volume))
	return playerVolume{App: m.Site, Level: l, Muted: l == 0}
}

func setAwayVolume(m MediaInfo, level *int, muted *bool) error {
	v := awayVolume(m)
	want := v.Level
	if level != nil {
		want = max(0, min(100, *level))
	}
	web.mu.Lock()
	t := web.tabs[m.web]
	if muted != nil && *muted && t != nil {
		if v.Level > 0 {
			t.loud = v.Level
		}
		want = 0
	} else if muted != nil && want == 0 && t != nil {
		if want = t.loud; want == 0 {
			want = 50
		}
	}
	web.mu.Unlock()
	if v.App == "" || web.run(m.web, webCmd{Op: "volume", Level: want}) != nil {
		return errors.New(T("Ce lecteur n'accepte pas cette commande."))
	}
	return nil
}

// -------------------------------------------------------------- pochettes

// Les serveurs d'images des lecteurs, et rien d'autre : Declic n'ouvre pas une
// adresse quelconque parce qu'une page la lui donne.
var webArtHosts = []string{"ytimg.com", "ggpht.com", "googleusercontent.com", "scdn.co", "spotifycdn.com", "dzcdn.net", "sndcdn.com", "mzstatic.com", "cdn.discordapp.com", "flavibot.xyz"}

func webArtOK(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil || len(s) > 1000 {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return slices.ContainsFunc(webArtHosts, func(ok string) bool { return h == ok || strings.HasSuffix(h, "."+ok) })
}

func webArtID(urls []string) string {
	f := fnv.New64a()
	for _, u := range urls {
		f.Write([]byte(u + "\n"))
	}
	return fmt.Sprintf("w%x", f.Sum64())
}

var webArtHTTP = http.Client{Timeout: 6 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 3 || !webArtOK(r.URL.String()) {
		return http.ErrUseLastResponse
	}
	return nil
}}

type webArt struct {
	id    string
	data  []byte
	retry time.Time
}

var webArts struct {
	mu   sync.Mutex
	list []webArt // les dernières, la plus récente en tête
}

// webArtBytes : la pochette de l'onglet montré, téléchargée une seule fois.
func webArtBytes(id string) []byte {
	var urls []string
	web.mu.Lock()
	for _, t := range web.tabs {
		if len(t.st.Art) > 0 && webArtID(t.st.Art) == id {
			urls = t.st.Art
		}
	}
	web.mu.Unlock()
	webArts.mu.Lock()
	defer webArts.mu.Unlock()
	for _, a := range webArts.list {
		if a.id == id && (a.data != nil || time.Now().Before(a.retry)) {
			return a.data
		}
	}
	if len(urls) == 0 {
		return nil
	}
	a := webArt{id: id, retry: time.Now().Add(30 * time.Second)}
	for _, u := range urls[:min(len(urls), 4)] {
		if a.data = webFetchArt(u); a.data != nil {
			break
		}
	}
	webArts.list = append([]webArt{a}, slices.DeleteFunc(webArts.list, func(x webArt) bool { return x.id == id })...)
	webArts.list = webArts.list[:min(len(webArts.list), 6)]
	return a.data
}

func webFetchArt(u string) []byte {
	r, err := webArtHTTP.Get(u)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 5<<20+1))
	if err != nil || len(b) > 5<<20 || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return nil
	}
	return b
}

// ------------------------------------------------- fichiers de l'extension

func extDir() string { return filepath.Join(dataDir(), "extension-navigateur") }

func extVersion() string {
	b, _ := extFS.ReadFile("extension/manifest.json")
	var m struct{ Version string }
	_ = json.Unmarshal(b, &m)
	return m.Version
}

type extLinkFile struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// writeExtension écrit (ou met à jour) les fichiers dans dir et rend la clé de
// l'extension, gardée d'une fois sur l'autre.
func writeExtension(dir string, port int) (string, error) {
	err := fs.WalkDir(extFS, "extension", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "extension")))
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		b, err := extFS.ReadFile(path.Clean(p))
		if err != nil {
			return err
		}
		if old, err := os.ReadFile(to); err == nil && string(old) == string(b) {
			return nil
		}
		return writeFileAtomic(to, b)
	})
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, extLink)
	var l extLinkFile
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &l)
	}
	if len(l.Token) >= 32 && l.Port == port {
		return l.Token, nil
	}
	if len(l.Token) < 32 {
		l.Token = randomHex(24)
	}
	l.Port = port
	b, _ := json.Marshal(l)
	return l.Token, writeFileAtomic(file, b)
}

// applyWebExt met l'extension en route ou l'arrête, selon les réglages.
func (a *App) applyWebExt() {
	cfg := a.store.Config()
	token := ""
	if cfg.WebExt {
		var err error
		if token, err = writeExtension(extDir(), cfg.EditorPort); err != nil {
			logf("extension de navigateur : %v", err)
		}
	}
	web.mu.Lock()
	defer web.mu.Unlock()
	web.on, web.token = cfg.WebExt && token != "", token
	if !web.on {
		for id := range web.tabs {
			web.drop(id)
		}
		web.shown, web.last = "", time.Time{}
	}
}

// ----------------------------------------------------------------- adresses

// extHandler : les seules adresses ouvertes à l'extension.
func extHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ext/hello", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]bool{"ok": true}) })
	mux.HandleFunc("POST /ext/state", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tab   string    `json:"tab"`
			Site  string    `json:"site"`
			State *webState `json:"state"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil || body.Tab == "" || len(body.Tab) > 80 {
			writeErr(w, 400, "données invalides")
			return
		}
		web.setState(body.Tab, body.Site, body.State)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /ext/wait", func(w http.ResponseWriter, r *http.Request) {
		if c := web.next(r.URL.Query().Get("tab"), r.Context().Done(), webWait); c != nil {
			writeJSON(w, 200, c)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /ext/done", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			N  int  `json:"n"`
			OK bool `json:"ok"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body) == nil {
			web.finish(body.N, body.OK)
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.mu.Lock()
		on, token := web.on, web.token
		web.mu.Unlock()
		from := r.Header.Get("Origin")
		if !on || token == "" || !eq(r.Header.Get("X-Declic-Ext"), token) || from != "" && from != "chrome-extension://"+extID {
			writeErr(w, 403, "accès refusé")
			return
		}
		web.mu.Lock()
		web.last = time.Now()
		web.mu.Unlock()
		w.Header().Set("X-Declic-Ext-Version", extVersion())
		mux.ServeHTTP(w, r)
	})
}

func (a *App) webExtRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/webext", func(w http.ResponseWriter, r *http.Request) {
		web.mu.Lock()
		defer web.mu.Unlock()
		now, apps := time.Now(), []string{}
		for _, t := range web.tabs {
			if web.alive(t, now) && !slices.Contains(apps, t.st.App) {
				apps = append(apps, t.st.App)
			}
		}
		slices.Sort(apps)
		writeJSON(w, 200, map[string]any{"on": web.on, "dir": physicalPath(extDir()), "seen": !web.last.IsZero(), "apps": apps})
	})
	api.HandleFunc("POST /api/webext/open", func(w http.ResponseWriter, r *http.Request) {
		plat.OpenFolder(physicalPath(extDir()))
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
