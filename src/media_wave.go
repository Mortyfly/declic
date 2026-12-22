package main

import (
	"math"
	"net/http"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// La forme d'onde du morceau en cours : une hauteur pour chacun de ses 150
// tronçons, notée au fil de l'écoute. Declic la suit dès qu'un widget Média
// est affiché quelque part, et encore dix minutes après : le grand widget
// ouvert en plein milieu d'un morceau montre ce qui a déjà été joué.
// 1 Ko par morceau, en mémoire seulement ; aucun son n'est gardé.

const (
	waveParts = 150
	waveSongs = 40
	waveAfter = 10 * time.Minute
)

type songWave struct {
	key string
	sum [waveParts]float32 // énergie entendue dans le tronçon
	n   [waveParts]uint32  // échantillons entendus
}

type waveRecorder struct {
	mu      sync.Mutex
	asked   time.Time
	running bool
	songs   []*songWave // le plus récent d'abord
	on      bool        // un morceau joue
	pos     float64     // sa position (ms) à l'instant « at »
	dur     float64
	at      time.Time
}

var waves waveRecorder

func songKey(m MediaInfo) string { return m.Title + "|" + m.Artist }

// see : un widget vient de lire l'état de la lecture.
func (wr *waveRecorder) see(m MediaInfo) {
	wr.mu.Lock()
	defer wr.mu.Unlock()
	wr.asked = time.Now()
	wr.track(m)
	if wr.running || !wr.on {
		return
	}
	wr.running = true
	safeGo("forme d'onde", wr.follow)
}

// track note le morceau et sa position (verrou tenu).
func (wr *waveRecorder) track(m MediaInfo) {
	wr.on = m.Playing && m.DurationMs > 0 && m.Title != ""
	if !wr.on {
		return
	}
	wr.pos, wr.dur, wr.at = float64(m.PositionMs), float64(m.DurationMs), time.Now()
	k := songKey(m)
	for i, s := range wr.songs {
		if s.key == k {
			if i > 0 {
				copy(wr.songs[1:i+1], wr.songs[:i])
				wr.songs[0] = s
			}
			return
		}
	}
	wr.songs = append([]*songWave{{key: k}}, wr.songs[:min(len(wr.songs), waveSongs-1)]...)
}

func (wr *waveRecorder) follow() {
	quiet := time.Now()
	for {
		live.listen()
		time.Sleep(time.Second)
		m, _ := plat.MediaNow()
		wr.mu.Lock()
		wr.track(m)
		if wr.on {
			quiet = time.Now()
		}
		if time.Since(wr.asked) > waveAfter || time.Since(quiet) > 20*time.Second {
			wr.running, wr.on = false, false
			wr.mu.Unlock()
			return
		}
		wr.mu.Unlock()
	}
}

// hear : du son vient de sortir du PC.
func (wr *waveRecorder) hear(s []float32, at time.Time) {
	sum := 0.0
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	if len(s) == 0 || sum == 0 {
		return
	}
	wr.mu.Lock()
	defer wr.mu.Unlock()
	if !wr.on || len(wr.songs) == 0 {
		return
	}
	p := (wr.pos + float64(at.Sub(wr.at).Milliseconds())) / wr.dur
	if p < 0 || p >= 1 {
		return
	}
	i := int(p * waveParts)
	wr.songs[0].sum[i] += float32(sum)
	wr.songs[0].n[i] += uint32(len(s))
}

// shape : les hauteurs de 0 (pas entendu) à 100, le passage le plus fort en haut.
func (wr *waveRecorder) shape(key string) []int {
	wr.mu.Lock()
	defer wr.mu.Unlock()
	out := make([]int, waveParts)
	for _, s := range wr.songs {
		if s.key != key {
			continue
		}
		var rms [waveParts]float64
		top := 0.0
		for i, n := range s.n {
			if n > 0 {
				rms[i] = math.Sqrt(float64(s.sum[i]) / float64(n))
				top = max(top, rms[i])
			}
		}
		for i, v := range rms {
			if v > 0 {
				out[i] = max(4, int(100*math.Pow(v/top, 1.6)+0.5))
			}
		}
	}
	return out
}

func mediaWaveRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/media/wave", func(w http.ResponseWriter, r *http.Request) {
		m, _ := plat.MediaNow()
		k := songKey(m)
		writeJSON(w, 200, map[string]any{"key": k, "wave": waves.shape(k)})
	})
}
