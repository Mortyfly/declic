package main

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Le son qui sort du PC, vu par les widgets : hauteur des bandes (le dessin du
// grand widget Média) et tempo (la mascotte danse en rythme).
//
// Declic écoute seulement la sortie audio, jamais le micro, et seulement
// pendant qu'une page le demande : rien n'est enregistré ni gardé, il ne
// reste que des hauteurs de barres et un nombre de battements par minute.

const (
	beatFFT    = 1024
	beatHop    = 512
	beatBands  = 24
	beatKeep   = 8 * time.Second         // mémoire de l'analyse
	liveIdle   = 6 * time.Second         // plus personne ne regarde : arrêt
	liveSilent = 1500 * time.Millisecond // silence : la danse reprend son rythme à elle
)

type beatTracker struct {
	fps    float64
	buf    []float32 // échantillons en attente (mono)
	win    []float64
	bins   [beatBands + 1]int
	low    int // nombre de bandes sous 200 Hz
	prev   [beatBands]float64
	env    []float64 // attaques du son, une valeur par tranche
	last   time.Time // milieu de la dernière tranche
	agc    float64
	n      int
	frames [][beatBands]uint8 // dernières barres
	seq    int
	loudAt time.Time
	bpm    float64
	conf   float64
	beat   time.Time // un temps fort récent
	cand   float64
	candN  int
	re, im []float64
}

func newBeatTracker(rate int) *beatTracker {
	b := &beatTracker{fps: float64(rate) / beatHop, win: make([]float64, beatFFT), re: make([]float64, beatFFT), im: make([]float64, beatFFT)}
	for i := range b.win {
		b.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/beatFFT)
	}
	hz := float64(rate) / beatFFT
	for i := range b.bins { // bandes régulières à l'oreille, de 45 Hz à 12 kHz
		k := int(math.Round(45 * math.Pow(12000.0/45, float64(i)/beatBands) / hz))
		if i > 0 && k <= b.bins[i-1] {
			k = b.bins[i-1] + 1
		}
		b.bins[i] = min(max(k, 1), beatFFT/2)
		if i > 0 && float64(b.bins[i])*hz < 200 {
			b.low = i
		}
	}
	return b
}

// add : des échantillons, le dernier entendu à l'instant « at ».
func (b *beatTracker) add(s []float32, at time.Time) {
	if !b.last.IsZero() && at.Sub(b.last) > time.Second { // reprise après un silence : on repart de zéro
		b.env, b.buf, b.bpm, b.candN = b.env[:0], b.buf[:0], 0, 0
	}
	b.buf = append(b.buf, s...)
	hop := time.Duration(float64(time.Second) / b.fps)
	for len(b.buf) >= beatFFT {
		left := len(b.buf) - beatFFT/2 // du milieu de la tranche à la fin
		b.slice(at.Add(-time.Duration(float64(left) / beatHop * float64(hop))))
		b.buf = append(b.buf[:0], b.buf[beatHop:]...)
	}
}

func (b *beatTracker) slice(at time.Time) {
	loud := 0.0
	for i := range b.re {
		v := float64(b.buf[i])
		loud = max(loud, math.Abs(v))
		b.re[i], b.im[i] = v*b.win[i], 0
	}
	if loud > 0.0008 {
		b.loudAt = at
	}
	fft(b.re, b.im)
	var mag [beatBands]float64
	peak, flux := 0.0, 0.0
	for i := range mag {
		for k := b.bins[i]; k < max(b.bins[i+1], b.bins[i]+1) && k < beatFFT/2; k++ {
			mag[i] = max(mag[i], math.Hypot(b.re[k], b.im[k]))
		}
		mag[i] *= 1 + 0.09*float64(i) // les aigus ont moins d'énergie
		peak = max(peak, mag[i])
	}
	b.agc = max(peak, b.agc*0.9985, 0.02) // volume bas ou fort : même dessin
	for i := range mag {
		l := math.Log1p(60 * mag[i] / b.agc)
		if d := l - b.prev[i]; d > 0 {
			if i < b.low {
				d *= 2.2 // la grosse caisse donne le temps
			}
			flux += d
		}
		b.prev[i] = l
	}
	b.last = at
	b.env = append(b.env, flux)
	if limit := int(beatKeep.Seconds() * b.fps); len(b.env) > limit {
		b.env = append(b.env[:0], b.env[len(b.env)-limit:]...)
	}
	b.n++
	if b.n%3 == 0 {
		var f [beatBands]uint8
		for i := range mag {
			if v := 1 + math.Log10(max(mag[i]/b.agc, 1e-3))/2; v > 0 && loud > 0.0008 {
				f[i] = uint8(math.Round(100 * min(1, v*v)))
			}
		}
		b.frames = append(b.frames, f)
		if len(b.frames) > 60 {
			b.frames = append(b.frames[:0], b.frames[len(b.frames)-60:]...)
		}
		b.seq++
	}
	if b.n%int(b.fps/2) == 0 {
		b.tempo()
	}
}

// tempo : la répétition la plus nette des attaques, puis la place des temps.
func (b *beatTracker) tempo() {
	n := len(b.env)
	if float64(n) < 3.5*b.fps {
		return
	}
	// Attaques seules : au-dessus de la moyenne des environs.
	e, half := make([]float64, n), int(b.fps*0.2)
	sum := 0.0
	for i := 0; i < min(half, n); i++ {
		sum += b.env[i]
	}
	for i := range e {
		if i+half < n {
			sum += b.env[i+half]
		}
		if i-half-1 >= 0 {
			sum -= b.env[i-half-1]
		}
		cnt := min(n-1, i+half) - max(0, i-half) + 1
		e[i] = max(0, b.env[i]-sum/float64(cnt))
	}
	// Autocorrélation, jusqu'à huit temps lents.
	ac := make([]float64, min(n*3/4, int(5*b.fps)))
	for l := range ac {
		for i := l; i < n; i++ {
			ac[l] += e[i] * e[i-l]
		}
		ac[l] /= float64(n - l)
	}
	if ac[0] <= 0 {
		b.conf = 0
		return
	}
	at := func(x float64) float64 {
		i := int(x)
		if i+1 >= len(ac) {
			return -1
		}
		f := x - float64(i)
		return ac[i]*(1-f) + ac[i+1]*f
	}
	score := func(bpm float64, upto int) float64 {
		lag, s, c := 60*b.fps/bpm, 0.0, 0.0
		for k := 1; k <= upto; k++ {
			v := at(lag * float64(k))
			if v < 0 {
				break
			}
			s += v
			c++
		}
		if c == 0 {
			return 0
		}
		return s / c / ac[0]
	}
	best, top := 0.0, 0.0
	for bpm := 62.0; bpm <= 185; bpm += 0.5 {
		d := math.Log2(bpm / 118)
		if s := score(bpm, 4) * math.Exp(-d*d*0.9); s > top {
			best, top = bpm, s
		}
	}
	if best == 0 {
		b.conf = 0
		return
	}
	fine, topf := best, 0.0
	for bpm := best - 1.5; bpm <= best+1.5; bpm += 0.05 {
		if s := score(bpm, 8); s > topf {
			fine, topf = bpm, s
		}
	}
	b.conf = score(fine, 4)
	// Un tempo installé ne change que s'il insiste.
	switch {
	case b.bpm == 0 || math.Abs(fine-b.bpm)/b.bpm < 0.03:
		if b.bpm == 0 {
			b.bpm = fine
		} else {
			b.bpm += (fine - b.bpm) * 0.35
		}
		b.candN = 0
	case b.candN > 0 && math.Abs(fine-b.cand)/b.cand < 0.03:
		if b.candN++; b.candN >= 4 {
			b.bpm, b.candN = fine, 0
		}
	default:
		b.cand, b.candN = fine, 1
	}
	// Place des temps : le décalage où tombent le plus d'attaques.
	per := 60 * b.fps / b.bpm
	bestPhi, topPhi := 0.0, -1.0
	for phi := 0.0; phi < per; phi += 0.5 {
		s, w := 0.0, 1.0
		for x := float64(n-1) - phi; x >= 1; x -= per {
			i := int(x)
			f := x - float64(i)
			v := e[i] * (1 - f)
			if i+1 < n {
				v += e[i+1] * f
			}
			s += v * w
			w *= 0.93
		}
		if s > topPhi {
			bestPhi, topPhi = phi, s
		}
	}
	b.beat = b.last.Add(-time.Duration(bestPhi / b.fps * float64(time.Second)))
}

// fft sur place (taille : puissance de deux).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		wr, wi := math.Cos(-2*math.Pi/float64(size)), math.Sin(-2*math.Pi/float64(size))
		for i := 0; i < n; i += size {
			cr, ci := 1.0, 0.0
			for k := i; k < i+size/2; k++ {
				m := k + size/2
				tr, ti := re[m]*cr-im[m]*ci, re[m]*ci+im[m]*cr
				re[m], im[m] = re[k]-tr, im[k]-ti
				re[k], im[k] = re[k]+tr, im[k]+ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// ---------------------------------------------------------------- à la demande

type liveAudio struct {
	mu     sync.Mutex
	on     bool
	asked  time.Time // une page dessine le son ou danse dessus
	heard  time.Time // la forme d'onde suit le morceau (media_wave.go)
	failed time.Time
	t      *beatTracker
	rate   int
}

var live liveAudio

// touch : une page regarde ; l'écoute démarre, et s'arrête d'elle-même quand
// plus rien n'est demandé.
func (l *liveAudio) touch() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = time.Now()
	l.start()
}

// listen : écoute légère, pour la forme d'onde seule (ni bandes ni tempo).
func (l *liveAudio) listen() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.heard = time.Now()
	l.start()
}

// listening : l'écoute de la sortie est ouverte.
func (l *liveAudio) listening() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.on
}

// watched : quelqu'un regarde (verrou tenu).
func (l *liveAudio) watched() bool { return time.Since(l.asked) < liveIdle }

// start (verrou tenu).
func (l *liveAudio) start() {
	if l.on || time.Since(l.failed) < 20*time.Second {
		return
	}
	l.on, l.t = true, nil
	safeGo("son en direct", func() {
		defer func() {
			l.mu.Lock()
			l.on, l.t = false, nil
			l.mu.Unlock()
		}()
		err := captureOutput(func() (bool, time.Duration) {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.watched() {
				return true, 15 * time.Millisecond
			}
			l.t = nil
			return time.Since(l.heard) < liveIdle, 120 * time.Millisecond // plus rare : le PC se repose
		}, func(s []float32, rate int, at time.Time) {
			waves.hear(s, at)
			l.mu.Lock()
			defer l.mu.Unlock()
			if !l.watched() {
				return
			}
			if l.t == nil || l.rate != rate {
				l.t, l.rate = newBeatTracker(rate), rate
			}
			l.t.add(s, at)
		})
		if err != nil {
			l.mu.Lock()
			l.failed = time.Now()
			l.mu.Unlock()
			logf("son en direct : %v", err)
		}
	})
}

type liveState struct {
	On     bool               `json:"on"`
	Sound  bool               `json:"sound"`             // du son sort en ce moment
	BPM    float64            `json:"bpm,omitempty"`     // 0 : pas (encore) de tempo net
	Ago    int64              `json:"beatAgo,omitempty"` // dernier temps fort, il y a tant de ms
	FPS    float64            `json:"fps,omitempty"`     // barres par seconde
	Seq    int                `json:"seq"`
	Frames [][beatBands]uint8 `json:"frames,omitempty"`
}

func (l *liveAudio) state(since int) liveState {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := liveState{On: l.on}
	t := l.t
	if t == nil {
		return out
	}
	now := time.Now()
	out.Sound = now.Sub(t.loudAt) < liveSilent
	if out.Sound && t.bpm > 0 && t.conf > 0.12 {
		out.BPM = math.Round(t.bpm*10) / 10
		out.Ago = now.Sub(t.beat).Milliseconds()
	}
	out.FPS, out.Seq = math.Round(t.fps/3*100)/100, t.seq
	if since >= 0 {
		n := t.seq - since
		if since == 0 || since > t.seq || n > 30 {
			n = 12
		}
		n = min(n, len(t.frames))
		out.Frames = append([][beatBands]uint8{}, t.frames[len(t.frames)-n:]...)
	}
	return out
}

func liveRoutes(api *http.ServeMux) {
	// ?since=N : les barres depuis ce numéro (absent : le tempo seulement).
	api.HandleFunc("GET /api/audio/live", func(w http.ResponseWriter, r *http.Request) {
		since := -1
		if v := r.URL.Query().Get("since"); v != "" {
			since, _ = strconv.Atoi(v)
		}
		live.touch()
		writeJSON(w, 200, live.state(max(-1, since)))
	})
}
