package main

import (
	"bufio"
	"image"
	"image/color"
	"image/gif"
	"os"
	"sort"
	"time"
)

// GIF animé de l'écran : réduit à 960 pixels de large, 255 couleurs choisies
// sur la première image, et seulement la partie qui change d'une image à l'autre.

const gifMaxWidth = 960

type gifWriter struct {
	path   string
	sw, sh int // image reçue
	w, h   int // image écrite
	pal    color.Palette
	near   [1 << 15]int16 // couleur 15 bits → indice de palette + 1
	last   []uint8        // indices affichés
	anim   gif.GIF
	at     time.Duration
}

func newGIFWriter(path string, w, h int) (*gifWriter, error) {
	f, err := os.Create(path) // le dossier est vérifié avant de commencer à filmer
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	g := &gifWriter{path: path, sw: w, sh: h, w: w, h: h}
	if w > gifMaxWidth {
		g.w, g.h = gifMaxWidth, max(1, h*gifMaxWidth/w)
	}
	return g, nil
}

// shrink : moyenne des pixels de chaque case (texte lisible une fois réduit).
func (g *gifWriter) shrink(b []byte) []uint16 {
	out := make([]uint16, g.w*g.h)
	for y := 0; y < g.h; y++ {
		y0, y1 := y*g.sh/g.h, max(y*g.sh/g.h+1, (y+1)*g.sh/g.h)
		for x := 0; x < g.w; x++ {
			x0, x1 := x*g.sw/g.w, max(x*g.sw/g.w+1, (x+1)*g.sw/g.w)
			var r, gr, bl, n int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					i := (yy*g.sw + xx) * 4
					bl, gr, r = bl+int(b[i]), gr+int(b[i+1]), r+int(b[i+2])
					n++
				}
			}
			out[y*g.w+x] = uint16(r/n>>3)<<10 | uint16(gr/n>>3)<<5 | uint16(bl/n>>3)
		}
	}
	return out
}

func rgb15(c uint16) (int, int, int) {
	f := func(v uint16) int { v &= 31; return int(v<<3 | v>>2) }
	return f(c >> 10), f(c >> 5), f(c)
}

func (g *gifWriter) buildPalette(px []uint16) {
	count := map[uint16]int{}
	for _, c := range px {
		count[c]++
	}
	keys := make([]uint16, 0, len(count))
	for k := range count {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if count[keys[i]] != count[keys[j]] {
			return count[keys[i]] > count[keys[j]]
		}
		return keys[i] < keys[j]
	})
	g.pal = color.Palette{color.RGBA{}} // 0 : inchangé (transparent)
	add := func(r, gr, b int) { g.pal = append(g.pal, color.RGBA{uint8(r), uint8(gr), uint8(b), 255}) }
	// Une grille de 125 couleurs réparties, puis les plus présentes.
	for i := 0; i < 125; i++ {
		add(i/25*255/4, i/5%5*255/4, i%5*255/4)
	}
	for _, k := range keys {
		if len(g.pal) >= 256 {
			break
		}
		add(rgb15(k))
	}
}

func (g *gifWriter) index(c uint16) uint8 {
	if v := g.near[c]; v > 0 {
		return uint8(v - 1)
	}
	r, gr, b := rgb15(c)
	best, bi := 1<<30, 1
	for i, p := range g.pal[1:] {
		q := p.(color.RGBA)
		dr, dg, db := r-int(q.R), gr-int(q.G), b-int(q.B)
		if d := 3*dr*dr + 6*dg*dg + db*db; d < best {
			best, bi = d, i+1
		}
	}
	g.near[c] = int16(bi) + 1
	return uint8(bi)
}

func (g *gifWriter) Frame(b []byte, at time.Duration) error {
	px := g.shrink(b)
	if g.pal == nil {
		g.buildPalette(px)
	}
	cur := make([]uint8, len(px))
	box := image.Rectangle{}
	for i, c := range px {
		cur[i] = g.index(c)
		if g.last == nil || cur[i] != g.last[i] {
			box = box.Union(image.Rect(i%g.w, i/g.w, i%g.w+1, i/g.w+1))
		}
	}
	n := len(g.anim.Image)
	if n > 0 {
		g.anim.Delay[n-1] += int((at - g.at) / (10 * time.Millisecond))
		g.at += (at - g.at) / (10 * time.Millisecond) * (10 * time.Millisecond)
	}
	if box.Empty() {
		return nil // rien n'a changé : l'image précédente dure plus longtemps
	}
	img := image.NewPaletted(box, g.pal)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			i := y*g.w + x
			if g.last == nil || cur[i] != g.last[i] {
				img.SetColorIndex(x, y, cur[i])
			}
		}
	}
	g.last = cur
	g.anim.Image = append(g.anim.Image, img)
	g.anim.Delay = append(g.anim.Delay, 0)
	g.anim.Disposal = append(g.anim.Disposal, gif.DisposalNone)
	return nil
}

func (g *gifWriter) Close() error {
	if n := len(g.anim.Delay); n > 0 {
		g.anim.Delay[n-1] = max(g.anim.Delay[n-1], 10)
	}
	g.anim.Config = image.Config{Width: g.w, Height: g.h, ColorModel: g.pal}
	f, err := os.Create(g.path)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	err = gif.EncodeAll(w, &g.anim)
	if e := w.Flush(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}
