package main

import (
	"encoding/binary"
	"math"
	"runtime"
	"sync"
)

// ---------------------------------------------------------------------------
// Qualité des sons de la soundboard. Un mp3 poussé à fond dépasse le maximum
// une fois décodé : converti tout de suite en 16 bits, ses crêtes étaient
// écrasées (ça grésille), même joué ensuite à 30 %. Ici, le son reste en
// virgule flottante : les crêtes sont gardées, le volume appliqué, et le son
// part déjà à la fréquence des cartes son (48 kHz), pour que ni Windows ni un
// câble virtuel n'aient à le convertir au plus vite.

const (
	soundRate     = 48000
	resampleHalf  = 24  // zéros du filtre, de chaque côté
	resampleSteps = 512 // finesse de sa table
)

// floatSound range des échantillons flottants (1 = maximum) en PCM 16 bits,
// ramenés sous le maximum ; Gain rend leur niveau d'origine à la lecture.
func floatSound(f []float32, ch, rate int) *pcmSound {
	f = resample(f, ch, rate, soundRate)
	peak := 1.0
	for _, v := range f {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	out := make([]byte, len(f)*2)
	for i, v := range f {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(int16(math.Round(float64(v)/peak*32767))))
	}
	return &pcmSound{Data: out, Channels: ch, Rate: soundRate, Gain: peak}
}

// play : le son prêt à partir, en flottant 32 bits, au volume demandé. S'il
// dépasse encore le maximum, tout baisse d'un coup (jamais d'écrêtage) ; un
// fondu de 4 ms aux deux bouts évite un claquement.
func (s *pcmSound) play(volume float64) []byte {
	if volume < 0 || volume > 1 {
		volume = 1
	}
	g := volume * math.Max(1, s.Gain)
	n := len(s.Data) / 2
	top := 0.0
	for i := range n {
		top = math.Max(top, math.Abs(float64(int16(binary.LittleEndian.Uint16(s.Data[i*2:])))))
	}
	if m := top / 32767 * g; m > 0.98 {
		g *= 0.98 / m
	}
	frames := n / max(1, s.Channels)
	fade := max(1, min(s.Rate*4/1000, frames/2))
	out := make([]byte, n*4)
	for i := range n {
		v := float64(int16(binary.LittleEndian.Uint16(s.Data[i*2:]))) / 32767 * g
		if at := i / max(1, s.Channels); at < fade {
			v *= float64(at) / float64(fade)
		} else if left := frames - 1 - at; left < fade {
			v *= math.Max(0, float64(left)) / float64(fade)
		}
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(float32(v)))
	}
	return out
}

// resample change la fréquence avec un filtre à sinus cardinal fenêtré : pas
// de sifflement ajouté dans les aigus, contrairement aux conversions rapides.
func resample(in []float32, ch, from, to int) []float32 {
	if from == to || from <= 0 || ch <= 0 || len(in) < ch {
		return in
	}
	const half, steps = resampleHalf, resampleSteps
	cut := math.Min(1, float64(to)/float64(from)) * 0.97
	tab := make([]float64, half*steps+2)
	for i := range tab {
		x := float64(i) / steps
		if x >= half {
			continue
		}
		w := 0.42 + 0.5*math.Cos(math.Pi*x/half) + 0.08*math.Cos(2*math.Pi*x/half) // Blackman
		s := 1.0
		if x > 0 {
			s = math.Sin(math.Pi*x) / (math.Pi * x)
		}
		tab[i] = s * w * cut
	}
	frames := len(in) / ch
	outN := int(int64(frames) * int64(to) / int64(from))
	out := make([]float32, outN*ch)
	// Par morceaux, un par cœur : un long son reste prêt en un instant.
	var wg sync.WaitGroup
	part := max(4096, outN/max(1, runtime.NumCPU()/2)+1)
	for a := 0; a < outN; a += part {
		wg.Add(1)
		go func(a, b int) {
			defer wg.Done()
			resamplePart(in, out, tab, ch, from, to, a, b, cut)
		}(a, min(outN, a+part))
	}
	wg.Wait()
	return out
}

func resamplePart(in, out []float32, tab []float64, ch, from, to, a, b int, cut float64) {
	const half, steps = resampleHalf, resampleSteps
	frames, span := len(in)/ch, half/cut
	acc := make([]float64, ch)
	for o := a; o < b; o++ {
		at := float64(o) * float64(from) / float64(to)
		for c := range acc {
			acc[c] = 0
		}
		sum := 0.0
		for i := max(0, int(math.Ceil(at-span))); i <= min(frames-1, int(at+span)); i++ {
			p := math.Abs(at-float64(i)) * cut * steps
			k := int(p)
			if k >= half*steps {
				continue
			}
			w := tab[k] + (tab[k+1]-tab[k])*(p-float64(k))
			sum += w
			for c := range acc {
				acc[c] += w * float64(in[i*ch+c])
			}
		}
		for c, v := range acc {
			if sum > 0.5 { // gain exact, quel que soit le décalage
				v /= sum
			}
			out[o*ch+c] = float32(v)
		}
	}
}
