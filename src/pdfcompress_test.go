//go:build !windows

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// photoLike : une image qui se compresse comme une photo (dégradés + grain).
func photoLike(w, h int, gray bool) image.Image {
	r := rand.New(rand.NewSource(7))
	if gray {
		im := image.NewGray(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				im.Pix[y*im.Stride+x] = uint8((x*255/w+y*255/h)/2 + r.Intn(24))
			}
		}
		return im
	}
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.RGBA{uint8(x*255/w) ^ uint8(r.Intn(16)), uint8(y * 255 / h), uint8((x + y) % 256), 255})
		}
	}
	return im
}

func TestCompressPDF(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	var files []string
	for i, gray := range []bool{false, true, false} {
		var b bytes.Buffer
		name := "scan" + string(rune('a'+i))
		if i == 2 { // PNG : image stockée sans perte dans le PDF
			_ = png.Encode(&b, photoLike(1900, 2500, gray))
			name += ".png"
		} else {
			_ = jpeg.Encode(&b, photoLike(2400, 3200, gray), &jpeg.Options{Quality: 95})
			name += ".jpg"
		}
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, b.Bytes(), 0o644)
		files = append(files, p)
	}
	src := filepath.Join(dir, "scan.pdf")
	if err := imagesToPDF(files, src, "a4"); err != nil {
		t.Fatal(err)
	}
	var last int64
	for _, lv := range []string{"light", "medium", "strong"} {
		out := filepath.Join(dir, "out-"+lv+".pdf")
		before, after, err := compressPDF(src, out, lv)
		if err != nil {
			t.Fatal(lv, err)
		}
		if after >= before/2 {
			t.Fatalf("%s : %d → %d, gain trop faible", lv, before, after)
		}
		if last != 0 && after >= last {
			t.Fatalf("%s n'est pas plus léger que le niveau précédent (%d ≥ %d)", lv, after, last)
		}
		last = after
		if n, err := api.PageCountFile(out); err != nil || n != 3 {
			t.Fatal(lv, n, err)
		}
		if err := api.ValidateFile(out, pdfConf()); err != nil {
			t.Fatal(lv, "PDF allégé invalide :", err)
		}
		t.Logf("%s : %s → %s", lv, humanSize(before), humanSize(after))
	}
	// Un PDF déjà léger n'est pas réécrit.
	small := filepath.Join(dir, "out-strong.pdf")
	again := filepath.Join(dir, "again.pdf")
	b, a, err := compressPDF(small, again, "strong")
	if err != nil || a < b {
		if _, e := os.Stat(again); e == nil && a >= b {
			t.Fatal("fichier créé sans gain")
		}
	}
	_ = err
}

func TestCompressAction(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	var b bytes.Buffer
	_ = jpeg.Encode(&b, photoLike(2400, 3200, false), &jpeg.Options{Quality: 95})
	img := filepath.Join(dir, "photo.jpg")
	_ = os.WriteFile(img, b.Bytes(), 0o644)
	src := filepath.Join(dir, "doc.pdf")
	if err := imagesToPDF([]string{img}, src, "a4"); err != nil {
		t.Fatal(err)
	}
	sc := &Shortcut{ID: "c", Name: "c", Actions: []Action{
		A("pdf_compress", "path", "{{entrée}}", "level", "medium"),
		A("text", "text", "{{résultat}}|{{gain}}"),
	}}
	r := app.engine.Run(sc, src, "menu clic droit")
	if !r.OK {
		t.Fatal(r.Error)
	}
	parts := strings.Split(r.Result, "|")
	if !strings.HasSuffix(parts[0], "doc (allégé).pdf") || !strings.Contains(parts[1], "→") {
		t.Fatal(r.Result)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("original touché")
	}
}

func TestSplitChosenPages(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	var imgs []string
	for i := 0; i < 5; i++ {
		var b bytes.Buffer
		_ = png.Encode(&b, photoLike(60, 80, true))
		p := filepath.Join(dir, "p"+string(rune('1'+i))+".png")
		_ = os.WriteFile(p, b.Bytes(), 0o644)
		imgs = append(imgs, p)
	}
	src := filepath.Join(dir, "cinq.pdf")
	if err := imagesToPDF(imgs, src, "a4"); err != nil {
		t.Fatal(err)
	}
	run := func(pages string) []string {
		sc := &Shortcut{ID: "s", Name: "s", Actions: []Action{A("pdf_split", "path", "{{entrée}}", "pages", pages)}}
		r := app.engine.Run(sc, src, "menu clic droit")
		if !r.OK {
			t.Fatal(pages, r.Error)
		}
		return strings.Split(r.Result, "\n")
	}
	if l := run(""); len(l) != 5 {
		t.Fatal("toutes les pages :", l)
	}
	l := run("2, 4-")
	if len(l) != 3 || !strings.HasSuffix(l[0], "cinq - page 2.pdf") || !strings.HasSuffix(l[2], "cinq - page 5.pdf") {
		t.Fatal(l)
	}
	for _, p := range l {
		if n, err := api.PageCountFile(p); err != nil || n != 1 {
			t.Fatal(p, n, err)
		}
	}
	sc := &Shortcut{ID: "s", Name: "s", Actions: []Action{A("pdf_split", "path", "{{entrée}}", "pages", "9")}}
	if r := app.engine.Run(sc, src, "menu clic droit"); r.OK {
		t.Fatal("page inexistante acceptée")
	}
}
