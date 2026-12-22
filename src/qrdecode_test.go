package main

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"strings"
	"testing"
)

// Deux codes produits par la bibliothèque de la page « QR code » (web/qrcode.js).
var qrSamples = []struct{ text, rows string }{
	{"https://exemple.fr/a?b=1", `#######.#...#.#.#.#######
#.....#.##.#.##...#.....#
#.###.#...#..#.#..#.###.#
#.###.#.#..###.#..#.###.#
#.###.#....######.#.###.#
#.....#...#.#.#.#.#.....#
#######.#.#.#.#.#.#######
........#.##...##........
#.##.###.##...###.#..#.##
#.#.##..##.##....#.#...#.
#.#..###.##.#.#.#####....
.#####..#######......##..
#..##.##.#...#.#.##.#.###
..#..#.....#.#.######...#
.###..##.##.#.#.##..#.##.
#...#...#.#.#.#######...#
....######.#.#.##########
........#.#.##..#...#.#.#
#######.#.####..#.#.#.###
#.....#.#...#.###...#..#.
#.###.#...##....######..#
#.###.#.#...####.##.#####
#.###.#.#.###....##.#.##.
#.....#..##..###.##.#.#..
#######.#.#..#...########`},
	{"Été à Lorient ✓", `#######..######...#######
#.....#....#.#.#..#.....#
#.###.#...###.###.#.###.#
#.###.#.###.#.....#.###.#
#.###.#...#.#...#.#.###.#
#.....#.#.##..#...#.....#
#######.#.#.#.#.#.#######
........#.#.##..#........
.##...#...#.####..##.#...
#..#.#..#.#.#.###..#.#.##
####..###.#...###..####.#
#..#....#.##..###....###.
#..#####.##..##.#.##.###.
...#.#.#.#..##.##.#......
#############.##...##..#.
.......####.#...###...###
###.###....###.#######.##
........#####.#.#...#.#..
#######..#.##.#.#.#.#.#..
#.....#...##..###...#....
#.###.#..#..##########..#
#.###.#..###..##.#..#..#.
#.###.#.#..###.#...#.####
#.....#.##..#.#.#..####..
#######....##.#.##.####.#`},
}

// drawQR dessine le code dans une image, tourné de deg degrés.
func drawQR(rows []string, cell, deg float64, w, h int, dark, light color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	n := float64(len(rows))
	sin, cos := math.Sincos(deg * math.Pi / 180)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)+0.5-float64(w)/2, float64(y)+0.5-float64(h)/2
			u, v := (dx*cos+dy*sin)/cell+n/2, (dy*cos-dx*sin)/cell+n/2
			c := light
			if u >= 0 && v >= 0 && u < n && v < n && rows[int(v)][int(u)] == '#' {
				c = dark
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func TestDecodeQR(t *testing.T) {
	white, black := color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	for _, s := range qrSamples {
		rows := strings.Split(s.rows, "\n")
		for _, c := range []struct{ cell, deg float64 }{{2, 0}, {3, 0}, {4.4, 0}, {8, 90}, {7, 12}, {6, 200}, {20, 0}} {
			side := int(float64(len(rows))*c.cell*1.5) + 20
			got, err := decodeQR(drawQR(rows, c.cell, c.deg, side, side+30, black, white))
			if err != nil || len(got) != 1 || got[0] != s.text {
				t.Errorf("%q, module %.1f, %v° : %q %v", s.text, c.cell, c.deg, got, err)
			}
		}
		// Clair sur fond sombre, puis quelques modules abîmés.
		if got, err := decodeQR(drawQR(rows, 6, 0, 400, 400, color.RGBA{230, 230, 235, 255}, color.RGBA{30, 30, 40, 255})); err != nil || got[0] != s.text {
			t.Errorf("couleurs inversées : %q %v", got, err)
		}
		img := drawQR(rows, 6, 0, 400, 400, black, white)
		for y := 0; y < 14; y++ {
			for x := 0; x < 14; x++ {
				img.Set(200+x, 215+y, black)
			}
		}
		if got, err := decodeQR(img); err != nil || got[0] != s.text {
			t.Errorf("code taché : %q %v", got, err)
		}
	}
	if _, err := decodeQR(image.NewRGBA(image.Rect(0, 0, 300, 200))); err == nil {
		t.Error("une image vide ne contient pas de QR code")
	}
}

// Toutes les tailles et tous les niveaux : fichier produit à part
// (DECLIC_QR_ALL = tableau JSON de {text, rows}).
func TestDecodeQRAll(t *testing.T) {
	p := os.Getenv("DECLIC_QR_ALL")
	if p == "" {
		t.Skip("DECLIC_QR_ALL absent")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var all []struct {
		Text  string
		Level string
		Rows  []string
	}
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, s := range all {
		side := len(s.Rows)*4 + 40
		got, err := decodeQR(drawQR(s.Rows, 4, 0, side, side, color.Black, color.White))
		if err != nil || got[0] != s.Text {
			bad++
			t.Errorf("version %d%s : %v", (len(s.Rows)-17)/4, s.Level, err)
		}
	}
	t.Logf("%d codes lus sur %d", len(all)-bad, len(all))
}
