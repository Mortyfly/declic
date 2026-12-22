package main

import (
	"encoding/binary"
	"math"
	"testing"
)

// rms du signal moins la sinusoïde attendue : ce que la conversion ajoute.
func residue(out []float32, freq float64) (level, noise float64) {
	n := 0
	for i := 4800; i < len(out)-4800; i++ {
		w := 0.5 * math.Sin(2*math.Pi*freq*float64(i)/soundRate)
		noise += (float64(out[i]) - w) * (float64(out[i]) - w)
		level += w * w
		n++
	}
	return math.Sqrt(level / float64(n)), math.Sqrt(noise / float64(n))
}

func TestResampleClean(t *testing.T) {
	for _, f := range []float64{100, 1000, 8000, 15000} {
		in := make([]float32, 44100)
		for i := range in {
			in[i] = float32(0.5 * math.Sin(2*math.Pi*f*float64(i)/44100))
		}
		out := resample(in, 1, 44100, soundRate)
		if len(out) != soundRate {
			t.Fatal(len(out))
		}
		l, n := residue(out, f)
		if db := 20 * math.Log10(n/l); db > -70 {
			t.Errorf("%v Hz : défaut à %.0f dB", f, db)
		}
	}
}

// Un son qui dépasse le maximum garde sa forme (pas d'écrêtage).
func TestLoudSoundNotClipped(t *testing.T) {
	in := make([]float32, soundRate)
	for i := range in {
		in[i] = float32(1.6 * math.Sin(2*math.Pi*440*float64(i)/soundRate))
	}
	s := floatSound(in, 1, soundRate)
	at := func(b []byte, i int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:])))
	}
	low, full := s.play(0.3), s.play(1)
	for i := 1000; i < 40000; i++ {
		if d := math.Abs(at(low, i) - 0.3*float64(in[i])); d > 0.001 {
			t.Fatalf("échantillon %d : écart %v", i, d)
		}
		if math.Abs(at(full, i)) > 0.981 {
			t.Fatalf("dépasse le maximum : %v", at(full, i))
		}
	}
	if at(full, 0) != 0 || math.Abs(at(full, soundRate-1)) > 0.001 {
		t.Fatal("pas de fondu aux deux bouts")
	}
}
