package main

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var iidAudioMeter = parseGUID("{C02216F6-8C67-4B5B-9D00-D008E73E0064}") // IAudioMeterInformation

// sessionPeak : niveau sonore instantané d'une session (0 : silence).
func sessionPeak(sav uintptr) float32 {
	if sav == 0 {
		return 0
	}
	var m uintptr
	if r, _, _ := syscall.SyscallN(vtbl(sav, 0), sav, uintptr(unsafe.Pointer(&iidAudioMeter)), uintptr(unsafe.Pointer(&m))); r != 0 || m == 0 {
		return 0
	}
	defer comRelease(m)
	var v uint32
	syscall.SyscallN(vtbl(m, 3), m, uintptr(unsafe.Pointer(&v))) // GetPeakValue
	return math.Float32frombits(v)
}

// ---------------------------------------------------------------------------
// Lecture en cours, quand Windows n'en sait pas assez.
//
// Certains lecteurs ne se déclarent pas à Windows (Nuvio et d'autres
// applis vidéo) : on les reconnaît au son qui sort de l'appli à ce moment,
// avec le titre de sa fenêtre. Cider se déclare, mais sans durée : sa
// télécommande locale (port 10767) la donne quand elle est ouverte.

// Applis qui font du son sans « lire » un média : appels, Declic lui-même.
var audioNotMedia = map[string]bool{
	"discord": true, "discordptb": true, "discordcanary": true, "teams": true, "ms-teams": true,
	"zoom": true, "skype": true, "slack": true, "telegram": true, "whatsapp": true, "signal": true,
	"steelseriessonar": true, "steelseriesgg": true, "voicemeeter": true, "voicemeeterpro": true, "voicemeeter8": true, "voicemeeter8x64": true, "voicemeeter_x64": true, "voicemeeterpro_x64": true, "wavelink": true, "obs64": true,
	"audiodg": true, "explorer": true, "shellexperiencehost": true, "systemsettings": true,
}

// guessKey envoie une touche à la fenêtre du lecteur reconnu au son.
func guessKey(vk uintptr) bool {
	mediaGuess.Lock()
	h := mediaGuess.hwnd
	mediaGuess.at = time.Time{} // relire l'état aussitôt après
	mediaGuess.Unlock()
	if h == 0 {
		return false
	}
	scan, _, _ := pMapVirtualKeyW.Call(vk, 0)
	r, _, _ := pPostMessageW.Call(h, 0x0100, vk, 1|scan<<16) // WM_KEYDOWN
	pPostMessageW.Call(h, 0x0101, vk, 1|scan<<16|0xC0000000) // WM_KEYUP
	return r != 0
}

var guessShown struct {
	sync.Mutex
	at time.Time
}

func markGuessShown(on bool) {
	guessShown.Lock()
	defer guessShown.Unlock()
	if on {
		guessShown.at = time.Now()
	} else {
		guessShown.at = time.Time{}
	}
}

func guessShownRecently() bool {
	guessShown.Lock()
	defer guessShown.Unlock()
	return !guessShown.at.IsZero() && time.Since(guessShown.at) < guessKeepFor
}

var mediaGuess struct {
	sync.Mutex
	at    time.Time
	info  MediaInfo
	ok    bool
	hwnd  uintptr              // fenêtre du lecteur reconnu (commandes)
	app   string               // son nom (minuscules)
	heard map[string]time.Time // dernier son entendu, par appli
	// Son jamais mesurable (mixage par un logiciel comme SteelSeries Sonar :
	// la mesure par appli reste à zéro) : une sortie audio ouverte vaut
	// lecture (la plupart des lecteurs la ferment en pause).
	meter map[string]bool
	live  map[string]bool
}

// Une session reste « active » pendant une pause : c'est le son réellement
// entendu qui dit si ça joue. Après une pause, le lecteur reste affiché un moment.
const (
	guessPlayingFor = 2500 * time.Millisecond
	guessKeepFor    = 10 * time.Minute
)

// mediaFromAudio : noWeb écarte les navigateurs (leur son est celui d'un réseau social).
func (p *winPlatform) mediaFromAudio(noWeb bool) (MediaInfo, bool) {
	mediaGuess.Lock()
	defer mediaGuess.Unlock()
	if time.Since(mediaGuess.at) < 1500*time.Millisecond && !(noWeb && mediaGuess.ok && isBrowserApp(mediaGuess.info.App)) {
		return mediaGuess.info, mediaGuess.ok
	}
	now := time.Now()
	mediaGuess.at, mediaGuess.ok, mediaGuess.info, mediaGuess.hwnd = now, false, MediaInfo{}, 0
	if mediaGuess.heard == nil {
		mediaGuess.heard, mediaGuess.meter = map[string]time.Time{}, map[string]bool{}
	}
	self := ""
	if exe, err := os.Executable(); err == nil {
		self = strings.ToLower(strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
	}
	names := processNamesByPID()
	var active []string
	mediaGuess.live = map[string]bool{}
	_ = withSessionStates(func(pid uint32, state int32, sav uintptr) error {
		if pid == 0 {
			return nil
		}
		n := strings.ToLower(sessionName(pid, names))
		if n == "" || n == self || strings.HasPrefix(n, "declic") || audioNotMedia[n] {
			return nil
		}
		if state == 1 {
			mediaGuess.live[n] = true
			if sessionPeak(sav) > 0.0005 {
				mediaGuess.heard[n], mediaGuess.meter[n] = now, true
			} else if !mediaGuess.meter[n] {
				mediaGuess.heard[n] = now
			}
		}
		// Entendue il y a peu : reste affichée, même sortie audio fermée (pause).
		if t, ok := mediaGuess.heard[n]; ok && now.Sub(t) < guessKeepFor && !slices.Contains(active, n) {
			active = append(active, n)
		}
		return nil
	})
	for n, t := range mediaGuess.heard {
		if now.Sub(t) >= guessKeepFor {
			delete(mediaGuess.heard, n)
		}
	}
	// Celle qui joue en ce moment d'abord ; à égalité, un lecteur de musique
	// passe avant un navigateur (dont un onglet peut garder le son ouvert).
	sort.SliceStable(active, func(i, j int) bool {
		a, b := active[i], active[j]
		if la, lb := mediaGuess.live[a], mediaGuess.live[b]; la != lb {
			return la
		}
		if ma, mb := isMusicApp(a), isMusicApp(b); ma != mb {
			return ma
		}
		return mediaGuess.heard[a].After(mediaGuess.heard[b])
	})
	if len(active) == 0 {
		return MediaInfo{}, false
	}
	// Le titre de la fenêtre de l'appli (souvent celui du film ou de l'épisode).
	for _, n := range active {
		if noWeb && isBrowserApp(n) {
			continue
		}
		for _, w := range p.Windows() {
			if strings.ToLower(strings.TrimSuffix(w.Process, filepath.Ext(w.Process))) != n {
				continue
			}
			app := strings.TrimSuffix(w.Process, filepath.Ext(w.Process))
			title := strings.TrimSpace(w.Title)
			if socialVideo(app, tabTitle(title), "") {
				continue
			}
			playing := now.Sub(mediaGuess.heard[n]) < guessPlayingFor
			if !mediaGuess.meter[n] {
				playing = mediaGuess.live[n]
			}
			m := MediaInfo{Playing: playing, Status: 5, App: app, Title: title, Guess: true}
			if playing {
				m.Status = 4
			}
			if strings.EqualFold(title, app) {
				m.Title = app
			} else {
				m.Artist = app
			}
			mediaGuess.info, mediaGuess.ok, mediaGuess.hwnd, mediaGuess.app = m, true, w.Handle, n
			return m, true
		}
	}
	return MediaInfo{}, false
}

var ciderCache struct {
	sync.Mutex
	at    time.Time
	info  MediaInfo
	ok    bool
	asked bool // ouvert : « joue-t-il ? » demandé aussi
}

// ciderRead relit la télécommande locale de Cider, toutes les deux secondes au plus.
func ciderRead(state bool) (MediaInfo, time.Duration, bool) {
	c := &ciderCache
	c.Lock()
	defer c.Unlock()
	if time.Since(c.at) > 2*time.Second || (state && !c.asked) {
		c.at, c.ok, c.asked = time.Now(), false, state
		var v struct {
			Info struct {
				Name   string  `json:"name"`
				Artist string  `json:"artistName"`
				Album  string  `json:"albumName"`
				Cur    float64 `json:"currentPlaybackTime"`
				Dur    int64   `json:"durationInMillis"`
			} `json:"info"`
		}
		if ciderGet("now-playing", &v) && (v.Info.Dur > 0 || v.Info.Name != "") {
			c.ok = true
			c.info = MediaInfo{Title: v.Info.Name, Artist: v.Info.Artist, Album: v.Info.Album, App: "Cider", Status: 5,
				PositionMs: int64(v.Info.Cur * 1000), DurationMs: v.Info.Dur}
			if state {
				var p struct {
					On bool `json:"is_playing"`
				}
				if c.info.Playing = ciderGet("is-playing", &p) && p.On; c.info.Playing {
					c.info.Status = 4
				}
			}
		}
	}
	return c.info, time.Since(c.at), c.ok
}

func ciderGet(path string, v any) bool {
	r, err := ciderHTTP.Get(ciderAPI + path)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	return r.StatusCode == 200 && json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v) == nil
}

// ciderNow : le morceau lu directement dans Cider, quand Windows ne répond plus.
func ciderNow() (MediaInfo, bool) {
	m, age, ok := ciderRead(true)
	if ok && m.Playing && m.DurationMs > 0 {
		m.PositionMs = min(m.DurationMs, m.PositionMs+age.Milliseconds())
	}
	return m, ok
}

// ciderControl : la commande directement à Cider.
func ciderControl(op string) bool {
	path := map[string]string{"playpause": "playpause", "play": "play", "pause": "pause", "stop": "stop", "next": "next", "prev": "previous"}[op]
	if path == "" {
		return false
	}
	r, err := ciderHTTP.Post(ciderAPI+path, "application/json", nil)
	if err != nil {
		return false
	}
	r.Body.Close()
	ciderCache.Lock()
	ciderCache.at = time.Time{}
	ciderCache.Unlock()
	return r.StatusCode == 200
}

// ciderTimeline : position et durée lues sur la télécommande locale de Cider
// (sans jeton : si Cider en exige un, on fait sans barre, comme avant).
func ciderTimeline(playing bool) (pos, dur int64, ok bool) {
	m, age, ok := ciderRead(false)
	if !ok || m.DurationMs == 0 {
		return 0, 0, false
	}
	pos = m.PositionMs
	if playing {
		pos += age.Milliseconds()
	}
	return min(pos, m.DurationMs), m.DurationMs, true
}
