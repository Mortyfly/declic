package main

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// QR codes : un texte ou un lien s'affiche en QR code sur le PC ; un fichier
// devient un lien de téléchargement temporaire (Wi-Fi, sans jeton, pour
// n'importe quel téléphone) ; le Wi-Fi du PC se partage d'un coup d'appareil photo.

var catalogQR = []ActionDef{
	{Type: "qr_show", Name: "Afficher un QR code", Category: catPhone, Glyph: "phone",
		Description: "Ouvre un QR code sur le PC, à scanner avec l'appareil photo d'un téléphone : un texte ou un lien ; un fichier (lien de téléchargement temporaire, même Wi-Fi) ; ou le Wi-Fi du PC pour s'y connecter sans taper le mot de passe.",
		Produces:    true, Summary: "{what}",
		Fields: []Field{
			{Key: "what", Label: "QR code de", Kind: "select", Default: "text", Options: opts("text", "Un texte ou un lien", "file", "Un ou plusieurs fichiers (téléchargement)", "wifi", "Le Wi-Fi du PC")},
			{Key: "text", Label: "Texte ou lien", Kind: "textarea", Template: true, Default: "{{presse-papier}}"},
			{Key: "path", Label: "Fichier(s), un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
			{Key: "minutes", Label: "Lien de fichier valable (minutes)", Kind: "text", Default: "30"},
		}},
}

type qrItem struct {
	Content string `json:"content"`
	Title   string `json:"title"`
	Sub     string `json:"sub"`
	Expires int64  `json:"expires,omitempty"` // ms ; 0 = pas de limite
}

type share struct {
	Path, Name string
	Expires    time.Time
	Temp       bool // archive créée pour l'occasion, supprimée à l'expiration
}

type qrState struct {
	mu     sync.Mutex
	items  map[string]qrItem
	shares map[string]*share
}

var qrs = &qrState{items: map[string]qrItem{}, shares: map[string]*share{}}

func (q *qrState) cleanup() {
	now := time.Now()
	for id, s := range q.shares {
		if now.After(s.Expires) {
			if s.Temp {
				_ = os.Remove(s.Path)
			}
			delete(q.shares, id)
		}
	}
}

// wifiQR suit le format reconnu par l'appareil photo de l'iPhone et d'Android.
func wifiQR(ssid, pass string) string {
	esc := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	if pass == "" {
		return "WIFI:T:nopass;S:" + esc.Replace(ssid) + ";;"
	}
	return "WIFI:T:WPA;S:" + esc.Replace(ssid) + ";P:" + esc.Replace(pass) + ";;"
}

// showQR prépare le contenu et ouvre la fenêtre ; renvoie ce qui est encodé.
func (a *App) showQR(kind, text, paths string, minutes int) (string, error) {
	var it qrItem
	switch kind {
	case "file":
		list := pathList(paths)
		if len(list) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		for _, p := range list {
			if _, err := os.Stat(p); err != nil {
				return "", fmt.Errorf("introuvable : %s", p)
			}
		}
		base := a.bridgeBase()
		if base == "" {
			return "", errors.New("le pont téléphone est coupé ou le PC n'est sur aucun réseau : à activer dans l'onglet Téléphone (le téléphone télécharge par le Wi-Fi)")
		}
		if minutes <= 0 || minutes > 24*60 {
			minutes = 30
		}
		sh := &share{Path: list[0], Name: filepath.Base(list[0]), Expires: time.Now().Add(time.Duration(minutes) * time.Minute)}
		if st, _ := os.Stat(list[0]); len(list) > 1 || st.IsDir() {
			dir := filepath.Join(dataDir(), "partage")
			_ = os.MkdirAll(dir, 0o700)
			name := "Fichiers " + time.Now().Format("2006-01-02 15-04") + ".zip"
			if len(list) == 1 {
				name = filepath.Base(list[0]) + ".zip"
			}
			z, err := zipPaths(list, filepath.Join(dir, randomHex(6)+".zip"))
			if err != nil {
				return "", err
			}
			sh = &share{Path: z, Name: name, Expires: sh.Expires, Temp: true}
		}
		id := randomHex(12)
		qrs.mu.Lock()
		qrs.cleanup()
		qrs.shares[id] = sh
		qrs.mu.Unlock()
		link := base + "/s/" + id + "/" + url.PathEscape(sh.Name)
		sub := fmt.Sprintf("À scanner avec l'appareil photo d'un téléphone connecté au même Wi-Fi. Lien valable %d min.", minutes)
		if len(list) > 1 {
			sub = fmt.Sprintf("%d fichiers, réunis dans un .zip. ", len(list)) + sub
		}
		it = qrItem{Content: link, Title: sh.Name, Sub: sub, Expires: sh.Expires.UnixMilli()}
	case "wifi":
		ssid := plat.WifiSSID()
		if ssid == "" {
			return "", errors.New("le PC n'est connecté à aucun Wi-Fi")
		}
		pass := plat.WifiPassword(ssid)
		it = qrItem{Content: wifiQR(ssid, pass), Title: "Wi-Fi « " + ssid + " »", Sub: "À scanner avec l'appareil photo : le téléphone propose de rejoindre le réseau, sans taper le mot de passe."}
	default:
		text = strings.TrimSpace(text)
		if text == "" {
			return "", errors.New("rien à mettre dans le QR code (le presse-papier est vide ?)")
		}
		if len(text) > 1500 {
			return "", errors.New("texte trop long pour un QR code lisible (1 500 caractères au plus)")
		}
		title, sub := "Texte", "À scanner avec l'appareil photo du téléphone : le texte s'affiche, prêt à copier."
		if urlInText.MatchString(text) && !strings.ContainsAny(text, " \n") {
			title, sub = "Lien", "À scanner avec l'appareil photo du téléphone pour ouvrir ce lien."
		}
		it = qrItem{Content: text, Title: title, Sub: sub}
	}
	id := randomHex(8)
	qrs.mu.Lock()
	qrs.items[id] = it
	qrs.mu.Unlock()
	plat.ShowPopup(a.editorURL() + "qr?id=" + id)
	return it.Content, nil
}

// Routes de l'éditeur : contenu d'un QR (la page qr.html l'affiche).
func (a *App) qrRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/qr/{id}", func(w http.ResponseWriter, r *http.Request) {
		qrs.mu.Lock()
		it, ok := qrs.items[r.PathValue("id")]
		qrs.mu.Unlock()
		if !ok {
			writeErr(w, 404, "QR code expiré")
			return
		}
		writeJSON(w, 200, it)
	})
	api.HandleFunc("POST /api/qr", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ What, Text, Path string }
		_ = readJSON(r, &body)
		content, err := a.showQR(body.What, body.Text, body.Path, 30)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"content": content})
	})
}

// Route du pont : téléchargement d'un fichier partagé par QR code (sans jeton,
// identifiant aléatoire à durée limitée, réseau local seulement).
func (b *Bridge) shareRoute(mux *http.ServeMux) {
	serve := func(w http.ResponseWriter, r *http.Request) {
		qrs.mu.Lock()
		qrs.cleanup()
		sh, ok := qrs.shares[r.PathValue("id")]
		qrs.mu.Unlock()
		if !ok {
			time.Sleep(300 * time.Millisecond)
			http.Error(w, "Lien expiré. Refaire le QR code sur le PC.", http.StatusGone)
			return
		}
		f, err := os.Open(sh.Path)
		if err != nil {
			http.Error(w, "Fichier introuvable sur le PC.", http.StatusNotFound)
			return
		}
		defer f.Close()
		st, _ := f.Stat()
		m := mimeFor(sh.Name)
		w.Header().Set("Content-Type", m)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		disp := "inline"
		if !safeInline(m) {
			disp = "attachment"
			w.Header().Set("Content-Security-Policy", "sandbox")
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": sh.Name}))
		w.Header().Set("Cache-Control", "no-store")
		b.event(r, "partage", sh.Name)
		if r.Method == http.MethodGet && r.Header.Get("Range") == "" {
			logf("partage par QR code : %s (%s)", sh.Name, strconv.FormatInt(st.Size(), 10))
		}
		http.ServeContent(w, r, sh.Name, st.ModTime(), f)
	}
	mux.HandleFunc("GET /s/{id}/{name}", serve)
	mux.HandleFunc("GET /s/{id}", serve)
}
