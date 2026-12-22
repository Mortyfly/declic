//go:build !windows

package main

import (
	"math"
	"time"
)

// captureOutput (simulé) : un rythme de batterie à 124 battements par minute.
func captureOutput(wanted func() (bool, time.Duration), sink func(s []float32, rate int, at time.Time)) error {
	const rate, chunk = 48000, 960
	start, n := time.Now(), 0
	for on, _ := wanted(); on; on, _ = wanted() {
		if d := time.Until(start.Add(time.Duration(n+chunk) * time.Second / rate)); d > 0 {
			time.Sleep(d)
		}
		s := make([]float32, chunk)
		for i := range s {
			s[i] = float32(drumLoop(float64(n+i)/rate, 124))
		}
		n += chunk
		sink(s, rate, start.Add(time.Duration(n)*time.Second/rate))
	}
	return nil
}

func drumLoop(t, bpm float64) float64 {
	per := 60 / bpm
	k := math.Mod(t, per)
	v := 0.7 * math.Exp(-k*18) * math.Sin(2*math.Pi*(50+90*math.Exp(-k*30))*k)
	h := math.Mod(t+per/2, per) // charleston à contretemps
	v += 0.12 * math.Exp(-h*60) * math.Sin(t*40000+7*math.Sin(t*91000))
	return v + 0.08*math.Sin(2*math.Pi*(220+110*math.Floor(math.Mod(t/per/4, 3)))*t)
}
