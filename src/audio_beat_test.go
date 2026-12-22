package main

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

// Un rythme connu doit donner son tempo (ou son double, sa moitié) et la place
// de ses temps.
func TestBeatTracker(t *testing.T) {
	for _, bpm := range []float64{84, 100, 124.6, 140, 172} {
		for _, rate := range []int{44100, 48000} {
			b, t0, per := newBeatTracker(rate), time.Now(), 60/bpm
			rnd := rand.New(rand.NewSource(3))
			buf := make([]float32, 700)
			n := 0
			for float64(n) < 14*float64(rate) {
				for i := range buf {
					x := float64(n+i) / float64(rate)
					k, h := math.Mod(x, per), math.Mod(x+per/2, per)
					v := 0.5*math.Exp(-k*18)*math.Sin(2*math.Pi*60*k) + 0.05*math.Exp(-h*60)*rnd.NormFloat64()
					buf[i] = float32(v*0.2 + 0.01*math.Sin(2*math.Pi*330*x) + 0.002*rnd.NormFloat64())
				}
				n += len(buf)
				b.add(buf, t0.Add(time.Duration(float64(n)/float64(rate)*float64(time.Second))))
			}
			ratio := b.bpm / bpm
			if math.Abs(ratio-1) > 0.012 && math.Abs(ratio-2) > 0.02 && math.Abs(ratio-0.5) > 0.006 {
				t.Errorf("%v bpm à %d Hz : trouvé %.1f", bpm, rate, b.bpm)
				continue
			}
			off := math.Mod(b.beat.Sub(t0).Seconds(), per)
			if off > per/2 {
				off -= per
			}
			if ratio > 0.75 && ratio < 1.5 && math.Abs(off) > 0.045 {
				t.Errorf("%v bpm à %d Hz : temps décalé de %.0f ms", bpm, rate, off*1000)
			}
			if b.conf < 0.12 || len(b.frames) == 0 {
				t.Errorf("%v bpm : confiance %.2f, %d barres", bpm, b.conf, len(b.frames))
			}
		}
	}
	// Le silence ne donne pas de tempo.
	b := newBeatTracker(48000)
	b.add(make([]float32, 48000*6), time.Now())
	if b.bpm != 0 && b.conf > 0.12 {
		t.Errorf("silence : %v bpm", b.bpm)
	}
}
