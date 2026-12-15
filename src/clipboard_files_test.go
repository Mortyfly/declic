//go:build !windows

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDropFilesRoundTrip(t *testing.T) {
	in := []string{`C:\Users\Alex\Images\été 🌞.jpg`, `D:\a.pdf`}
	if out := parseDropFiles(buildDropFiles(in)); len(out) != 2 || out[0] != in[0] || out[1] != in[1] {
		t.Fatalf("%q", out)
	}
	// variante ANSI
	b := make([]byte, 20)
	b[0] = 20
	b = append(b, []byte("C:\\x.txt\x00C:\\y.txt\x00\x00")...)
	if out := parseDropFiles(b); len(out) != 2 || out[1] != `C:\y.txt` {
		t.Fatalf("%q", out)
	}
	if parseDropFiles([]byte{1, 2}) != nil {
		t.Fatal("données courtes")
	}
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestClipboardImageToFiles(t *testing.T) {
	app, p := setup(t)
	pics := t.TempDir()
	p.Folders = map[string]string{"pictures": pics}

	// rien dans le presse-papier
	if r := run1(t, app, "", act("clipboard_files")); r.OK || !strings.Contains(r.Error, "ni fichier ni image") {
		t.Fatalf("%+v", r)
	}

	// image copiée → PNG enregistré → conversion JPEG → fichiers recopiés
	_ = p.ClipboardSetImagePNG(pngBytes(300, 100))
	r := run1(t, app, "", act("clipboard_files", "folder", ""),
		act("image_convert", "path", "{{résultat}}", "format", "jpeg"),
		act("clipboard_set_files", "path", "{{résultat}}"))
	if !r.OK || !strings.HasSuffix(r.Result, ".jpg") {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.Result, filepath.Join(pics, "Presse-papier Declic")) {
		t.Fatal(r.Result)
	}
	if fs, _ := p.ClipboardFiles(); len(fs) != 1 || fs[0] != r.Result {
		t.Fatalf("%q", fs)
	}

	// fichiers copiés dans l'Explorateur, filtre images
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "notes.pdf")
	_ = os.WriteFile(a, pngBytes(50, 50), 0o644)
	_ = os.WriteFile(b, []byte("%PDF"), 0o644)
	_ = p.ClipboardSetFiles([]string{a, b})
	if r := run1(t, app, "", act("clipboard_files", "filter", "images")); r.Result != a {
		t.Fatalf("%+v", r)
	}
	if r := run1(t, app, "", act("clipboard_files")); r.Result != a+"\n"+b {
		t.Fatalf("%+v", r)
	}
	// déjà en PNG : pas de copie inutile
	if r := run1(t, app, "", act("clipboard_files", "filter", "images"), act("image_convert", "path", "{{résultat}}", "format", "png")); r.Result != a {
		t.Fatalf("%+v", r)
	}
	// « seulement une image » alors que ce sont des fichiers
	if r := run1(t, app, "", act("clipboard_files", "what", "image")); r.OK {
		t.Fatal("aurait dû échouer")
	}
	// copier un fichier absent
	if r := run1(t, app, "", act("clipboard_set_files", "path", filepath.Join(dir, "absent.png"))); r.OK {
		t.Fatal("fichier absent accepté")
	}
}

func TestClipboardFilesTemplates(t *testing.T) {
	app, p := setup(t)
	pics := t.TempDir()
	p.Folders = map[string]string{"pictures": pics}
	for _, key := range []string{"clip-png", "clip-shrink", "clip-save"} {
		var tpl *Template
		for i := range templates {
			if templates[i].Key == key {
				tpl = &templates[i]
			}
		}
		if tpl == nil {
			t.Fatal("modèle absent", key)
		}
		_ = p.ClipboardSetImagePNG(pngBytes(3000, 1000))
		sc := tpl.Shortcut
		sc.ID, sc.Name = key, tpl.Name
		if r := app.engine.Run(&sc, "", "test"); !r.OK {
			t.Fatalf("%s : %+v", key, r)
		}
	}
	fs, _ := p.ClipboardFiles()
	_ = fs
}

func TestSendClipboardFilesToPhone(t *testing.T) {
	app, p := setup(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "doc.pdf")
	_ = os.WriteFile(f, []byte("%PDF"), 0o644)
	_ = p.ClipboardSetFiles([]string{f})
	if r := run1(t, app, "", act("send_iphone", "what", "clipboard", "notify", "false")); !r.OK || r.Result != "doc.pdf" {
		t.Fatalf("%+v", r)
	}
}
