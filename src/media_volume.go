package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// ---------------------------------------------------------------------------
// Le volume du lecteur en cours, plutôt que celui de Windows : avec un
// mélangeur (SteelSeries Sonar, Voicemeeter) ou une carte son externe, la
// sortie par défaut n'est pas forcément celle de la musique, ou son volume ne
// règle rien. Cider a sa propre barre, réglée par sa télécommande ; pour les
// autres, c'est leur ligne du mélangeur de Windows, quelle que soit la sortie.

type playerVolume struct {
	App   string `json:"app,omitempty"` // "" : aucun lecteur réglable, reste le volume du PC
	Level int    `json:"level"`
	Muted bool   `json:"muted"`
}

func plainName(s string) string {
	return strings.NewReplacer(" ", "", "_", "", "-", "", ".", "").Replace(strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(s, ".exe"), ".EXE")))
}

// playerSession : la ligne du mélangeur qui correspond au lecteur déclaré à
// Windows (« SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify » → « Spotify »).
func playerSession(app string, list []AudioSession) string {
	a := plainName(app)
	if a == "" {
		return ""
	}
	for id, name := range map[string]string{
		"308046b0af4a39cb": "firefox", // Firefox s'annonce par un numéro
		"zunemusic":        "microsoftmediaplayer",
		"zunevideo":        "microsoftmediaplayer",
	} {
		if strings.Contains(a, id) {
			a = name
		}
	}
	best, score := "", 0
	browser, playing := "", false
	for _, s := range list {
		n := plainName(s.Name)
		if len(n) < 3 {
			continue
		}
		k := 0
		switch {
		case n == a:
			k = 1000
		case strings.Contains(a, n):
			k = 100 + len(n)
		case len(a) >= 4 && strings.HasPrefix(n, a):
			k = 50
		case n == "amplibraryagent" && strings.Contains(a, "applemusic"):
			k = 40 // Apple Music joue par un second programme
		}
		if k > score {
			best, score = s.Name, k
		}
		if isBrowserApp(s.Name) && (browser == "" || s.Active && !playing) {
			browser, playing = s.Name, s.Active
		}
	}
	// Site installé comme une appli (YouTube Music, Deezer…), ou navigateur dont le
	// programme porte un autre nom (Helium : chrome.exe) : celui qui joue.
	if best == "" && (isBrowserApp(app) || strings.Contains(strings.ToLower(app), ".com") || strings.Contains(a, "crx")) {
		return browser
	}
	return best
}

func ciderVolume() (int, bool) {
	r, err := ciderHTTP.Get(ciderAPI + "volume")
	if err != nil {
		return 0, false
	}
	defer r.Body.Close()
	var v struct {
		Volume *float64 `json:"volume"`
	}
	if r.StatusCode != http.StatusOK || json.NewDecoder(r.Body).Decode(&v) != nil || v.Volume == nil {
		return 0, false
	}
	return max(0, min(100, int(*v.Volume*100+0.5))), true
}

func playerVolumeNow() (playerVolume, string) {
	m, _ := mediaNow()
	if m.away {
		return awayVolume(m), ""
	}
	list, _ := plat.AudioSessions()
	name := playerSession(m.App, list)
	out := playerVolume{}
	for _, s := range list {
		if s.Name == name && name != "" {
			out = playerVolume{App: prettyAppID(m.App), Level: s.Level, Muted: s.Muted}
			if out.App == "" {
				out.App = s.Name
			}
		}
	}
	if isCider(m.App) {
		if l, ok := ciderVolume(); ok {
			out.App, out.Level = "Cider", l
		}
	}
	return out, name
}

func isCider(app string) bool { return strings.Contains(strings.ToLower(app), "cider") }

func mediaVolumeRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/media/volume", func(w http.ResponseWriter, r *http.Request) {
		v, _ := playerVolumeNow()
		lvl, muted, _ := plat.MasterVolume()
		writeJSON(w, 200, map[string]any{"player": v, "pc": playerVolume{Level: lvl, Muted: muted}})
	})
	api.HandleFunc("POST /api/media/volume", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Level *int  `json:"level"`
			Muted *bool `json:"muted"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		if m, _ := mediaNow(); m.away {
			if err := setAwayVolume(m, body.Level, body.Muted); err != nil {
				writeErr(w, 409, err.Error())
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
		v, name := playerVolumeNow()
		if v.App == "" {
			writeErr(w, 409, T("Ce lecteur n'a pas de volume à lui en ce moment."))
			return
		}
		var err error
		if body.Level != nil {
			l := max(0, min(100, *body.Level))
			if v.App != "Cider" || ciderPost("volume", map[string]float64{"volume": float64(l) / 100}) != nil {
				err = plat.SetSessionVolume(name, l, -1)
			}
		}
		if err == nil && body.Muted != nil {
			mute := 0
			if *body.Muted {
				mute = 1
			}
			err = plat.SetSessionVolume(name, -1, mute)
		}
		if err != nil {
			writeErr(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
