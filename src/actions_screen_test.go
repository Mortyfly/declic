//go:build !windows

package main

import (
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTryBlock(t *testing.T) {
	app, _ := setup(t)
	fail := act("file_read", "path", filepath.Join(t.TempDir(), "absent.txt"))
	r := run1(t, app, "", act("try"), act("text", "text", "avant"), fail, act("text", "text", "jamais"), act("catch"),
		act("text", "text", "raté : {{erreur}}"), act("endtry"))
	if !r.OK || !strings.HasPrefix(r.Result, "raté : lecture impossible") {
		t.Fatalf("%+v", r)
	}
	r = run1(t, app, "", act("try"), act("text", "text", "bien"), act("catch"), act("text", "text", "raté"), act("endtry"))
	if !r.OK || r.Result != "bien" {
		t.Fatalf("sans échec : %+v", r)
	}
	// Un échec dans « En cas d'échec » remonte ; un arrêt voulu n'est pas un échec.
	if r = run1(t, app, "", act("try"), fail, act("catch"), fail, act("endtry")); r.OK {
		t.Fatalf("échec avalé : %+v", r)
	}
	if r = run1(t, app, "", act("try"), act("stop", "text", "fini"), act("catch"), act("text", "text", "raté"), act("endtry")); !r.Stopped || r.Result != "fini" {
		t.Fatalf("arrêt voulu : %+v", r)
	}
	if r = run1(t, app, "", act("try"), act("text", "text", "x")); r.OK {
		t.Fatal("bloc sans fin accepté")
	}
}

func savePNG(t *testing.T, p string, img image.Image) string {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestScreenSteps(t *testing.T) {
	app, p := setup(t)
	dir := t.TempDir()
	qr := savePNG(t, filepath.Join(dir, "code.png"), drawQR(strings.Split(qrSamples[0].rows, "\n"), 5, 0, 260, 260, color.Black, color.White))
	r := run1(t, app, "", act("qr_read", "source", "file", "path", qr, "open", "true"))
	if !r.OK || r.Result != qrSamples[0].text || !strings.Contains(strings.Join(p.Events, "\n"), "ouvrir \"https://exemple.fr") {
		t.Fatalf("QR code : %+v %v", r, p.Events)
	}
	if r = run1(t, app, "", act("qr_read")); r.OK {
		t.Fatal("écran sans code accepté")
	}

	p.Buttons = []string{"Enregistrer", "Annuler"}
	if r = run1(t, app, "", act("click_button", "name", "annuler", "wait", "0")); !r.OK || r.Result != "Annuler" {
		t.Fatalf("bouton : %+v", r)
	}
	if r = run1(t, app, "", act("click_button", "name", "Zorglub", "wait", "0")); r.OK {
		t.Fatal("bouton absent accepté")
	}

	// Filmer : un GIF lisible, dont seules les parties qui changent sont écrites.
	if r = run1(t, app, "", act("screen_record", "format", "gif", "seconds", "1", "folder", dir)); !r.OK {
		t.Fatalf("GIF : %+v", r)
	}
	f, err := os.Open(r.Result)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil || len(g.Image) < 5 || g.Config.Width != 200 || g.Image[1].Bounds().Dy() != 8 {
		t.Fatalf("GIF illisible : %v, %d images", err, len(g.Image))
	}
	total := 0
	for _, d := range g.Delay {
		total += d
	}
	if total < 80 || total > 140 {
		t.Errorf("durée du GIF : %d centièmes", total)
	}
	r = run1(t, app, "", act("screen_record", "op", "start", "folder", dir), act("wait", "seconds", "0.3"), act("screen_record", "op", "stop"))
	if !r.OK || !strings.HasSuffix(r.Result, ".mp4") || recorder.active() {
		t.Fatalf("commencer puis terminer : %+v", r)
	}
	if r = run1(t, app, "", act("screen_record", "op", "stop")); r.OK {
		t.Fatal("terminer sans avoir commencé")
	}
}

func TestBlurImage(t *testing.T) {
	app, p := setup(t)
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 37 % 251)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	src := savePNG(t, filepath.Join(t.TempDir(), "a.png"), img)
	p.Words = []OCRWord{
		{0, "Contact", 10, 10, 60, 14}, {0, "paul@exemple.fr", 80, 10, 120, 14}, {0, "tél", 210, 10, 20, 14}, {0, "06", 240, 10, 14, 14}, {0, "12", 260, 10, 14, 14}, {0, "34", 280, 10, 14, 14}, {0, "56", 300, 10, 14, 14}, {0, "78", 320, 10, 14, 14},
		{1, "Mot", 10, 50, 30, 14}, {1, "de", 45, 50, 14, 14}, {1, "passe", 65, 50, 40, 14}, {1, "Élodie", 120, 50, 40, 14},
	}
	same := func(path string, x, y int) bool {
		got, _, err := loadImage(path)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := got.At(x, y).RGBA()
		R, G, B, _ := img.At(x, y).RGBA()
		return r == R && g == G && b == B
	}
	r := run1(t, app, "", act("image_blur", "path", src, "how", "black"))
	if !r.OK || same(r.Result, 140, 17) || same(r.Result, 287, 17) || !same(r.Result, 30, 17) || !same(r.Result, 140, 57) {
		t.Fatalf("données privées : %+v", r)
	}
	r = run1(t, app, "", act("image_blur", "path", src, "how", "black", "what", "words", "words", "mot de passe, elodie"))
	if !r.OK || same(r.Result, 20, 57) || same(r.Result, 80, 57) || same(r.Result, 140, 57) || !same(r.Result, 140, 17) {
		t.Fatalf("mots précis : %+v", r)
	}
	if r = run1(t, app, "", act("image_blur", "path", src, "what", "zone", "zone", "0, 80, 50, 20")); !r.OK || same(r.Result, 11, 90) || !same(r.Result, 100, 90) {
		t.Fatalf("zone : %+v", r)
	}
}
