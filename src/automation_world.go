package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Déclencheurs du monde autour : notification d'une appli, lever et coucher du
// soleil, touches d'une manette, coin de l'écran, page web qui change. Comme
// les autres, rien ne tourne tant qu'aucune automatisation active ne s'en sert.

func init() {
	for k, v := range map[string]string{
		"notification": "à la réception d'une notification",
		"sun":          "au lever ou au coucher du soleil",
		"gamepad":      "sur une combinaison de manette",
		"corner":       "quand la souris va dans un coin",
		"web_page":     "quand une page web change",
	} {
		triggerLabels[k] = v
	}
}

type worldState struct {
	Places map[string][2]float64 `json:"places,omitempty"` // ville → latitude, longitude
	Pages  map[string]pageMemo   `json:"pages,omitempty"`  // déclencheur → dernier relevé
}

type pageMemo struct {
	At   int64  `json:"at"`
	Text string `json:"text"` // empreinte du texte suivi
	Seen bool   `json:"seen"` // le texte cherché était présent
}

type worldSensors struct {
	mu        sync.Mutex
	path      string
	loaded    bool
	st        worldState
	toastInit bool
	toasts    map[uint32]bool
	sunDay    map[string]string // déclencheur → jour déjà fait
	sunLast   time.Time
	geoTry    map[string]time.Time
	fast      bool // boucle rapide (manette, coins) en marche
	pageBusy  bool
}

func (w *worldSensors) load() {
	if w.loaded {
		return
	}
	w.loaded = true
	if w.path != "" {
		_ = loadJSON(w.path, &w.st)
	}
	if w.st.Places == nil {
		w.st.Places = map[string][2]float64{}
	}
	if w.st.Pages == nil {
		w.st.Pages = map[string]pageMemo{}
	}
}

func (w *worldSensors) save() {
	if w.path != "" {
		b, err := json.Marshal(w.st)
		if err == nil {
			err = writeFileAtomic(w.path, b)
		}
		if err != nil {
			logf("suivi des automatisations non enregistré : %v", err)
		}
	}
}

func triggerKey(sc *Shortcut, i int) string { return sc.ID + "#" + strconv.Itoa(i) }

// ---------------------------------------------------------------------------
// Notifications

// ToastInfo : une notification affichée par Windows.
type ToastInfo struct {
	ID          uint32
	App, AppID  string
	Title, Text string
}

func (a *Automations) checkToasts() {
	w := &a.world
	if !a.needs("notification") {
		w.mu.Lock()
		w.toastInit, w.toasts = false, nil
		w.mu.Unlock()
		return
	}
	list, err := plat.Notifications()
	if err != nil {
		return
	}
	w.mu.Lock()
	prev, first := w.toasts, !w.toastInit
	w.toasts, w.toastInit = map[uint32]bool{}, true
	for _, t := range list {
		w.toasts[t.ID] = true
	}
	w.mu.Unlock()
	if first {
		return // celles déjà là ne comptent pas
	}
	for _, n := range list {
		if prev[n.ID] || strings.Contains(strings.ToLower(foldName(n.App+" "+n.AppID)), "declic") {
			continue // les nôtres ne relancent rien
		}
		body := strings.TrimSpace(n.Title + "\n" + n.Text)
		a.fireEach("notification", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
			return body, matchAny(t.Match, n.App) && matchAny(t.Text, body)
		})
	}
}

// ---------------------------------------------------------------------------
// Soleil

// sunTime : lever ou coucher du soleil ce jour-là (équation usuelle, à une ou
// deux minutes près). false : le soleil ne se lève ou ne se couche pas.
func sunTime(day time.Time, lat, lon float64, rise bool) (time.Time, bool) {
	rad, deg := math.Pi/180, 180/math.Pi
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	n := math.Round(float64(noon.Unix())/86400 + 2440587.5 - 2451545.0)
	j := n - lon/360
	m := math.Mod(357.5291+0.98560028*j, 360)
	c := 1.9148*math.Sin(m*rad) + 0.02*math.Sin(2*m*rad) + 0.0003*math.Sin(3*m*rad)
	l := math.Mod(m+c+180+102.9372, 360)
	transit := 2451545.0 + j + 0.0053*math.Sin(m*rad) - 0.0069*math.Sin(2*l*rad)
	decl := math.Asin(math.Sin(l*rad) * math.Sin(23.4397*rad))
	cosH := (math.Sin(-0.833*rad) - math.Sin(lat*rad)*math.Sin(decl)) / (math.Cos(lat*rad) * math.Cos(decl))
	if cosH < -1 || cosH > 1 {
		return time.Time{}, false
	}
	h := math.Acos(cosH) * deg / 360
	if rise {
		h = -h
	}
	return time.Unix(int64((transit+h-2440587.5)*86400), 0).In(day.Location()), true
}

// place : coordonnées d'une ville, demandées une seule fois puis gardées.
func (a *Automations) place(city string) ([2]float64, error) {
	w, key := &a.world, strings.ToLower(strings.TrimSpace(city))
	if key == "" {
		return [2]float64{}, errors.New(T("ville à indiquer"))
	}
	w.mu.Lock()
	w.load()
	p, ok := w.st.Places[key]
	tried := w.geoTry[key]
	w.mu.Unlock()
	if ok {
		return p, nil
	}
	if time.Since(tried) < 10*time.Minute {
		return p, errors.New(T("ville introuvable pour l'instant"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_, lat, lon, err := geocode(ctx, city)
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil {
		if w.geoTry == nil {
			w.geoTry = map[string]time.Time{}
		}
		w.geoTry[key] = time.Now()
		return p, err
	}
	p = [2]float64{lat, lon}
	w.st.Places[key] = p
	w.save()
	return p, nil
}

func (a *Automations) sunTrigger(t Trigger, day time.Time) (time.Time, error) {
	p, err := a.place(t.Match)
	if err != nil {
		return time.Time{}, err
	}
	at, ok := sunTime(day, p[0], p[1], t.Op == "rise")
	if !ok {
		return at, errors.New(T("le soleil ne se couche pas ce jour-là"))
	}
	return at.Add(time.Duration(t.Level) * time.Minute), nil
}

func (a *Automations) checkSun(now time.Time) {
	if !a.needs("sun") {
		return
	}
	now = now.Round(0)
	w := &a.world
	w.mu.Lock()
	last := w.sunLast
	w.sunLast = now
	if w.sunDay == nil {
		w.sunDay = map[string]string{}
	}
	w.mu.Unlock()
	if last.IsZero() {
		return
	}
	a.fireEach("sun", func(t Trigger, i int, sc *Shortcut) (string, bool) {
		at, err := a.sunTrigger(t, now)
		// Sorti de veille plus d'une heure après : trop tard pour être utile.
		if err != nil || at.After(now) || !at.After(last) || now.Sub(at) > time.Hour {
			return "", false
		}
		key, day := triggerKey(sc, i), now.Format("2006-01-02")
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.sunDay[key] == day {
			return "", false
		}
		w.sunDay[key] = day
		return at.Format("15:04"), true
	})
}

// ---------------------------------------------------------------------------
// Manette et coins de l'écran : une boucle rapide, seulement si demandée.

var padButtons = []string{"up", "down", "left", "right", "start", "back", "ls", "rs", "lb", "rb", "lt", "rt", "a", "b", "x", "y"}

// padCombo : « back + A » → « a+back » (mêmes touches, même écriture).
func padCombo(s string) string {
	var l []string
	for _, p := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == '+' || r == ' ' || r == ',' }) {
		if slices.Contains(padButtons, p) && !slices.Contains(l, p) {
			l = append(l, p)
		}
	}
	slices.Sort(l)
	return strings.Join(l, "+")
}

const (
	fastTick   = 60 * time.Millisecond
	padHold    = 250 * time.Millisecond // une combinaison tenue, pas effleurée en jeu
	cornerHold = 350 * time.Millisecond
)

// holdOnce : vrai une seule fois, quand la même valeur est tenue assez longtemps.
type holdOnce struct {
	cur   string
	since time.Time
	done  bool
}

func (h *holdOnce) step(v string, now time.Time, min time.Duration) bool {
	if v != h.cur {
		h.cur, h.since, h.done = v, now, false
	}
	if v == "" || h.done || now.Sub(h.since) < min {
		return false
	}
	h.done = true
	return true
}

func (a *Automations) checkFast() {
	w := &a.world
	if !a.needs("gamepad", "corner") {
		return
	}
	w.mu.Lock()
	run := w.fast
	w.fast = true
	w.mu.Unlock()
	if run {
		return
	}
	go func() {
		tick := time.NewTicker(fastTick)
		defer tick.Stop()
		defer func() { w.mu.Lock(); w.fast = false; w.mu.Unlock() }()
		var pad, corner holdOnce
		usePad, useCorner := a.needs("gamepad"), a.needs("corner")
		for n := 1; ; n++ {
			select {
			case <-a.stop:
				return
			case now := <-tick.C:
				if n%50 == 0 { // toutes les 3 s : encore utile ?
					if usePad, useCorner = a.needs("gamepad"), a.needs("corner"); !usePad && !useCorner {
						return
					}
				}
				if usePad {
					a.stepPad(&pad, padCombo(strings.Join(plat.PadButtons(), "+")), now)
				}
				if useCorner {
					a.stepCorner(&corner, plat.MouseCorner(), now)
				}
			}
		}
	}()
}

func (a *Automations) stepPad(h *holdOnce, combo string, now time.Time) {
	if h.step(combo, now, padHold) {
		a.fireEach("gamepad", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
			return combo, padCombo(t.Match) == combo
		})
	}
}

func (a *Automations) stepCorner(h *holdOnce, c string, now time.Time) {
	if h.step(c, now, cornerHold) {
		a.fireEach("corner", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
			op := t.Op
			if op == "" {
				op = "top_left"
			}
			return c, op == c
		})
	}
}

// ---------------------------------------------------------------------------
// Page web

const minPageMinutes = 5 // pas de martèlement des sites

var (
	pageDrop  = regexp.MustCompile(`(?is)<(script|style|noscript|svg|template|head)\b.*?</(script|style|noscript|svg|template|head)>|<!--.*?-->`)
	pageBreak = regexp.MustCompile(`(?i)<(br|/p|/div|/li|/tr|/h[1-6]|/section|/article|/td)\b[^>]*>`)
	pageTag   = regexp.MustCompile(`(?s)<[^>]*>`)
)

// pageText : le texte visible d'une page, une ligne par bloc.
func pageText(src string) string {
	s := pageDrop.ReplaceAllString(src, " ")
	s = pageBreak.ReplaceAllString(s, "\n")
	s = html.UnescapeString(pageTag.ReplaceAllString(s, " "))
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func fetchPage(ctx context.Context, u string) (string, error) {
	if !strings.Contains(u, "://") {
		u = "https://" + u
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return "", errors.New(T("adresse web à indiquer"))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Declic)")
	resp, err := webClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf(T("la page a répondu %d"), resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	if err != nil {
		return "", err
	}
	return pageText(strings.ToValidUTF8(string(b), " ")), nil
}

// pageWatch : la partie suivie. Avec un texte, seules les lignes qui le contiennent.
func pageWatch(text, only string) (part string, found bool) {
	if strings.TrimSpace(only) == "" {
		return text, false
	}
	var keep []string
	for _, l := range strings.Split(text, "\n") {
		if matchAny(only, l) {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n"), len(keep) > 0
}

func (a *Automations) checkPages(now time.Time) {
	w := &a.world
	if !a.needs("web_page") {
		return
	}
	w.mu.Lock()
	if w.pageBusy {
		w.mu.Unlock()
		return
	}
	w.pageBusy = true
	w.load()
	w.mu.Unlock()
	defer func() { w.mu.Lock(); w.pageBusy = false; w.mu.Unlock() }()
	seen, dirty := map[string]bool{}, false
	a.fireEach("web_page", func(t Trigger, i int, sc *Shortcut) (string, bool) {
		key := triggerKey(sc, i) + "@" + t.Match + "|" + t.Op + "|" + t.Text
		seen[key] = true
		w.mu.Lock()
		old, known := w.st.Pages[key]
		w.mu.Unlock()
		every := time.Duration(max(t.Level, minPageMinutes)) * time.Minute
		if t.Level == 0 {
			every = time.Hour
		}
		if now.Sub(time.UnixMilli(old.At)) < every {
			return "", false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		text, err := fetchPage(ctx, strings.TrimSpace(t.Match))
		cancel()
		memo := pageMemo{At: now.UnixMilli(), Text: old.Text, Seen: old.Seen}
		fire, part := false, ""
		if err != nil {
			logf("page suivie %s : %v", hostOf(t.Match), err) // réessayée au prochain tour
			known = known && old.Text != ""
		} else {
			var found bool
			part, found = pageWatch(text, t.Text)
			memo.Text, memo.Seen = shortHash(part), found
			known = known && old.Text != ""
			switch t.Op {
			case "appears":
				fire = known && found && !old.Seen
			case "gone":
				fire = known && !found && old.Seen
			default:
				fire = known && memo.Text != old.Text
			}
		}
		w.mu.Lock()
		w.st.Pages[key] = memo
		w.mu.Unlock()
		dirty = true
		if t.Op == "" && t.Text != "" && part != "" {
			return preview(part, 1000), fire
		}
		return t.Match, fire
	})
	w.mu.Lock()
	defer w.mu.Unlock()
	for k := range w.st.Pages {
		if !seen[k] && !a.pageKept(k) {
			delete(w.st.Pages, k)
			dirty = true
		}
	}
	if dirty {
		w.save()
	}
}

// pageKept : fireEach s'arrête au premier déclencheur parti ; ceux d'après
// gardent leur relevé tant que leur raccourci existe.
func (a *Automations) pageKept(key string) bool {
	id, _, _ := strings.Cut(key, "#")
	sc, ok := a.app.store.Get(id)
	if !ok {
		return false
	}
	for i, t := range sc.Triggers {
		if t.Type == "web_page" && key == triggerKey(sc, i)+"@"+t.Match+"|"+t.Op+"|"+t.Text {
			return true
		}
	}
	return false
}

func (a *App) worldRoutes(api *http.ServeMux) {
	// Aide au réglage : ce que ce déclencheur verrait maintenant.
	api.HandleFunc("POST /api/triggers/probe", func(w http.ResponseWriter, r *http.Request) {
		var t Trigger
		if err := readJSON(r, &t); err != nil {
			writeErr(w, 400, "réglage illisible")
			return
		}
		switch t.Type {
		case "gamepad":
			writeJSON(w, 200, map[string]any{"value": padCombo(strings.Join(plat.PadButtons(), "+"))})
		case "sun":
			at, err := a.auto.sunTrigger(t, time.Now())
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"value": at.Format("15:04")})
		case "notification":
			l, err := plat.Notifications()
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			apps := []string{}
			for _, n := range l {
				if n.App != "" && !slices.Contains(apps, n.App) {
					apps = append(apps, n.App)
				}
			}
			writeJSON(w, 200, map[string]any{"apps": apps})
		case "web_page":
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			defer cancel()
			text, err := fetchPage(ctx, strings.TrimSpace(t.Match))
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			part, found := pageWatch(text, t.Text)
			writeJSON(w, 200, map[string]any{"value": preview(part, 400), "found": found})
		default:
			writeErr(w, 400, "réglage inconnu")
		}
	})
}

func newWorld(dir string) worldSensors {
	return worldSensors{path: filepath.Join(dir, "declencheurs.json")}
}

// cornerOf : le coin d'un écran où tombe un point ("" ailleurs).
func cornerOf(x, y, left, top, right, bottom int) string {
	const near = 2
	v, h := "", ""
	switch {
	case y <= top+near:
		v = "top"
	case y >= bottom-1-near:
		v = "bottom"
	}
	switch {
	case x <= left+near:
		h = "left"
	case x >= right-1-near:
		h = "right"
	}
	if v == "" || h == "" {
		return ""
	}
	return v + "_" + h
}

func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return "?"
}
