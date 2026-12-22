package main

import (
	"net/http"
	"os"
	"strings"
)

// ---------------------------------------------------------------------------
// Widgets : performances du PC et lecture en cours, pour la télécommande et
// l'accueil.

// PerfInfo : l'état du PC en ce moment (-1 : inconnu).
type PerfInfo struct {
	CPU        int     `json:"cpu"`
	GPU        int     `json:"gpu"`
	RAM        int     `json:"ram"`
	RAMUsedGB  float64 `json:"ramUsed"`
	RAMTotalGB float64 `json:"ramTotal"`
	DiskFreeGB float64 `json:"diskFree"`
	DiskTotal  float64 `json:"diskTotal"`
	Battery    int     `json:"battery"`
	Charging   bool    `json:"charging,omitempty"`
	Uptime     string  `json:"uptime,omitempty"`
}

var mediaOps = map[string]string{"playpause": "playpause", "next": "next", "prev": "prev", "volup": "volup", "voldown": "voldown", "mute": "mute"}

// widgetRoutes : mêmes adresses pour l'éditeur et pour le pont du téléphone.
func widgetRoutes(api *http.ServeMux) {
	widgetRoutes2(api)
	batteryRoutes(api)
	liveRoutes(api)
	mediaQueueRoutes(api)
	mediaVolumeRoutes(api)
	mediaWaveRoutes(api)
	api.HandleFunc("GET /api/perf", func(w http.ResponseWriter, r *http.Request) {
		p := plat.Perf()
		perfPast.add(float64(p.CPU), float64(p.GPU), float64(p.RAM))
		if r.URL.Query().Get("more") == "" {
			writeJSON(w, 200, p)
			return
		}
		writeJSON(w, 200, map[string]any{"now": p, "past": perfPast.list(), "apps": topApps()})
	})
	api.HandleFunc("GET /api/media", func(w http.ResponseWriter, r *http.Request) {
		m, err := mediaNow()
		if err != nil && m.Error == "" {
			m.Error = err.Error()
		}
		m.Music = m.isMusic()
		m.App = prettyAppID(m.App)
		if m.Site != "" {
			m.App = m.Site
		}
		heard.note(m)
		waves.see(m)
		if isCider(m.App) && m.DurationMs > 0 {
			m.Seek = true // par sa télécommande, voir /api/media/set
		}
		writeJSON(w, 200, m)
	})
	api.HandleFunc("POST /api/media/repair", func(w http.ResponseWriter, r *http.Request) {
		if err := plat.MediaRepair(); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/media/art", func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		var err error
		if v := r.URL.Query().Get("v"); strings.HasPrefix(v, "w") {
			b = webArtBytes(v)
		} else {
			b, err = os.ReadFile(mediaArtPath())
		}
		if err != nil || len(b) == 0 {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		ct := http.DetectContentType(b)
		if !strings.HasPrefix(ct, "image/") {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		_, _ = w.Write(b)
	})
	api.HandleFunc("POST /api/media/{op}", func(w http.ResponseWriter, r *http.Request) {
		op, ok := mediaOps[r.PathValue("op")]
		if !ok {
			writeErr(w, 400, T("commande inconnue"))
			return
		}
		if err := mediaKey(op, 1); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		buttons.forget("media")
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// prettyAppID : « Spotify.exe », « SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify » → « Spotify ».
func prettyAppID(id string) string {
	if i := strings.LastIndex(id, "!"); i >= 0 {
		id = id[i+1:]
	}
	id = strings.TrimSuffix(strings.TrimSuffix(id, ".exe"), ".EXE")
	if i := strings.LastIndexAny(id, `\/`); i >= 0 {
		id = id[i+1:]
	}
	if i := strings.IndexByte(id, '.'); i > 0 && len(id)-i > 20 && !strings.ContainsAny(id[i+1:], ".- _") {
		id = id[:i] // « Helium.BEN7YJ5P44LJY6BZH2CQCKAW6Q » : un navigateur et son profil
	}
	switch strings.ToLower(id) {
	case "app", "":
		return ""
	case "msedge":
		return "Edge"
	case "chrome":
		return "Chrome"
	case "firefox":
		return "Firefox"
	}
	return id
}
