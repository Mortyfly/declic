//go:build ignore

// Icônes de Déclic, tirées de la mascotte vue de face (grille FRONT de
// web/mascot.js, à garder en accord). Bibliothèque standard seulement.
//
//	go run tools/mascot/icons.go
//
// Écrit assets/app.ico, web/icon-64.png, web/icon-180.png et les images du
// paquet Store (packaging/store/Assets). L'icône du fichier .exe vient de
// rsrc_windows_amd64.syso, refait depuis assets/app.ico par le workflow de
// publication (ou à la main : windres, ou rc.exe + tools/winres/res2syso.go,
// voir build.sh). Sans cette étape, l'exe garde l'ancienne icône.
//
// Pixel art exact à toutes les tailles : une case de la grille = un nombre
// entier de pixels, sans lissage.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// Vue de face : # = corps, e = œil. Identique à FRONT dans web/mascot.js.
var front = []string{
	"....#....",
	"....#....",
	"....#....",
	"...###...",
	"...###...",
	"...###...",
	"..#####..",
	"..#####..",
	"..#####..",
	".#######.",
	".#e###e#.",
	".#e###e#.",
	"#########",
	"#########",
	"#########",
}

var (
	orange  = color.NRGBA{0xff, 0x6a, 0x13, 0xff}
	ink     = color.NRGBA{0x15, 0x12, 0x0e, 0xff}
	chassis = color.NRGBA{0x1d, 0x1b, 0x18, 0xff}
)

// icon dessine la mascotte (cell pixels par case) au centre d'une image w×h,
// sur un fond bg (nil = transparent).
func icon(w, h, cell int, bg *color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetNRGBA(x, y, *bg)
			}
		}
	}
	gw, gh := len(front[0]), len(front)
	ox, oy := (w-gw*cell)/2, (h-gh*cell)/2
	for r, row := range front {
		for c, ch := range row {
			var col color.NRGBA
			switch ch {
			case '#':
				col = orange
			case 'e':
				col = ink
			default:
				continue
			}
			for y := 0; y < cell; y++ {
				for x := 0; x < cell; x++ {
					img.SetNRGBA(ox+c*cell+x, oy+r*cell+y, col)
				}
			}
		}
	}
	return img
}

func sq(size, cell int) *image.NRGBA { return icon(size, size, cell, nil) }

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func writePNG(path string, img image.Image) {
	must(os.WriteFile(path, pngBytes(img), 0o644))
	fmt.Println(path)
}

// Fichier .ico aux images PNG (lu par Windows depuis Vista).
func writeICO(path string, imgs []*image.NRGBA) {
	var head, data bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&head, le, [3]uint16{0, 1, uint16(len(imgs))})
	off := 6 + 16*len(imgs)
	for _, im := range imgs {
		p := pngBytes(im)
		s := im.Bounds().Dx()
		b := byte(s)
		if s >= 256 {
			b = 0
		}
		head.Write([]byte{b, b, 0, 0})
		_ = binary.Write(&head, le, [2]uint16{1, 32})
		_ = binary.Write(&head, le, [2]uint32{uint32(len(p)), uint32(off)})
		off += len(p)
		data.Write(p)
	}
	must(os.WriteFile(path, append(head.Bytes(), data.Bytes()...), 0o644))
	fmt.Println(path)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	at := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }

	writeICO(at("assets/app.ico"), []*image.NRGBA{
		sq(16, 1), sq(20, 1), sq(24, 1), sq(32, 2), sq(40, 2), sq(48, 3), sq(64, 4), sq(256, 16),
	})
	writePNG(at("web/icon-64.png"), sq(64, 4))
	// Écran d'accueil iPhone : fond opaque (iOS arrondit lui-même les coins).
	writePNG(at("web/icon-180.png"), icon(180, 180, 8, &chassis))
	// Paquet Store : fond transparent, la tuile prend la couleur du système.
	writePNG(at("packaging/store/Assets/Square44x44Logo.png"), sq(44, 2))
	writePNG(at("packaging/store/Assets/StoreLogo.png"), sq(50, 3))
	writePNG(at("packaging/store/Assets/Square150x150Logo.png"), sq(150, 6))
	writePNG(at("packaging/store/Assets/Wide310x150Logo.png"), icon(310, 150, 6, nil))
}
