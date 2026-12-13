//go:build !windows

package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJPEG(t *testing.T, p string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x%h, color.RGBA{200, 30, 30, 255})
	}
	f, _ := os.Create(p)
	defer f.Close()
	_ = jpeg.Encode(f, img, nil)
}

func TestPDFActions(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "scan 2.jpg"), filepath.Join(dir, "scan 10.jpg"), filepath.Join(dir, "capture.png")
	writeJPEG(t, a, 600, 800)
	writeJPEG(t, b, 800, 600)
	_ = os.WriteFile(c, pngBytes(300, 200), 0o644)

	// Images → PDF, nom automatique = premier fichier (tri naturel : scan 2 avant scan 10)
	r := run1(t, app, b+"\n"+a, act("pdf_from_images", "path", "{{entrée}}"))
	if !r.OK || filepath.Base(r.Result) != "scan 2.pdf" {
		t.Fatalf("%+v", r)
	}
	pdf1 := r.Result
	if n, err := pdfPageCount(pdf1); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	// nom choisi + taille image
	r = run1(t, app, c, act("pdf_from_images", "path", "{{entrée}}", "pagesize", "image", "name", "Mon dossier.pdf"))
	if !r.OK || filepath.Base(r.Result) != "Mon dossier.pdf" {
		t.Fatalf("%+v", r)
	}
	pdf2 := r.Result
	// Assembler PDF + image
	r = run1(t, app, pdf1+"\n"+pdf2+"\n"+c, act("pdf_merge", "path", "{{entrée}}", "sort", "false", "name", "Tout"))
	if !r.OK {
		t.Fatal(r.Error)
	}
	all := r.Result
	if n, _ := pdfPageCount(all); n != 4 {
		t.Fatal("pages", n)
	}
	if r := run1(t, app, all, act("pdf_count")); r.Result != "4" {
		t.Fatal(r.Result)
	}
	// Extraire, séparer, pivoter, protéger, filigrane
	r = run1(t, app, all, act("pdf_pages", "pages", "2-3"))
	if n, _ := pdfPageCount(r.Result); !r.OK || n != 2 {
		t.Fatalf("%+v", r)
	}
	r = run1(t, app, all, act("pdf_split"))
	if l := strings.Split(r.Result, "\n"); !r.OK || len(l) != 4 || !strings.HasSuffix(l[3], "Tout - page 4.pdf") {
		t.Fatalf("%+v", r)
	}
	for _, x := range []Action{act("pdf_rotate"), act("pdf_protect", "password", "secret"), act("pdf_watermark", "text", "Pour le dossier de location")} {
		if r := run1(t, app, pdf1, x); !r.OK || !strings.HasSuffix(r.Result, ".pdf") {
			t.Fatalf("%s : %+v", x.Type, r)
		}
	}
	if r := run1(t, app, pdf1, act("pdf_protect", "password", "")); r.OK {
		t.Fatal("mot de passe vide accepté")
	}
	if r := run1(t, app, a, act("pdf_pages", "pages", "1")); r.OK {
		t.Fatal("une image n'est pas un PDF")
	}
	// Demander un nom : vide → nom d'origine
	if r := run1(t, app, a, act("ask_filename")); r.Result != "scan 2" {
		t.Fatal(r.Result)
	}
}

func TestTablesAndWord(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	csvp := filepath.Join(dir, "Ventes.csv")
	// CSV « Excel français » en Windows-1252 avec des accents
	_ = os.WriteFile(csvp, []byte("Produit;Prix;Qt\xe9\r\nCaf\xe9;3,5;2\r\nTh\xe9;\"2,0\";10\r\n"), 0o644)
	r := run1(t, app, csvp, act("table_convert"))
	if !r.OK || !strings.HasSuffix(r.Result, "Ventes.xlsx") {
		t.Fatalf("%+v", r)
	}
	rows, err := readXLSX(r.Result, "")
	if err != nil || len(rows) != 3 || rows[0][2] != "Qté" || rows[1][0] != "Café" || rows[1][1] != "3.5" {
		t.Fatalf("%q %v", rows, err)
	}
	back := run1(t, app, r.Result, act("table_convert"))
	if b, _ := os.ReadFile(back.Result); !strings.HasPrefix(string(b), "\xef\xbb\xbfProduit;Prix;Qté") {
		t.Fatalf("%q", b)
	}
	if r := run1(t, app, csvp, act("table_read", "what", "column", "ref", "A", "header", "true")); r.Result != "Café\nThé" {
		t.Fatalf("%q", r.Result)
	}
	if r := run1(t, app, csvp, act("table_read", "what", "cell", "ref", "C3")); r.Result != "10" {
		t.Fatalf("%q", r.Result)
	}
	docx := run1(t, app, "", act("text_to_docx", "text", "Bonjour\nLigne <2> & fin", "name", "Note", "folder", dir))
	if !docx.OK {
		t.Fatal(docx.Error)
	}
	if r := run1(t, app, docx.Result, act("docx_text")); r.Result != "Bonjour\nLigne <2> & fin" {
		t.Fatalf("%q", r.Result)
	}
}

func TestCleanURL(t *testing.T) {
	for in, want := range map[string]string{
		"Regarde https://youtu.be/abc?si=XYZ123 !":                    "Regarde https://youtu.be/abc !",
		"https://www.leboncoin.fr/ad/1?utm_source=ios&utm_medium=app": "https://www.leboncoin.fr/ad/1",
		"https://site.fr/page?id=4&fbclid=IwAR0x":                     "https://site.fr/page?id=4",
		"https://www.amazon.fr/Livre/dp/B0123/ref=sr_1_1?keywords=x":  "https://www.amazon.fr/Livre/dp/B0123?keywords=x",
		"(voir https://exemple.fr/a?gclid=1).":                        "(voir https://exemple.fr/a).",
		"https://www.youtube.com/watch?v=abc&feature=share&t=42":      "https://www.youtube.com/watch?t=42&v=abc",
		"pas de lien": "pas de lien",
	} {
		if got := cleanURLs(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}

// Chaque étape des modèles correspond au catalogue : type, champs, choix.
func TestTemplatesMatchCatalog(t *testing.T) {
	for _, tp := range templates {
		for i, a := range tp.Shortcut.Actions {
			def, ok := catalogByType[a.Type]
			if !ok {
				t.Errorf("%s étape %d : type inconnu %q", tp.Key, i+1, a.Type)
				continue
			}
			for k, v := range a.Params {
				if k == "saveAs" {
					continue
				}
				var f *Field
				for j := range def.Fields {
					if def.Fields[j].Key == k {
						f = &def.Fields[j]
					}
				}
				if f == nil {
					t.Errorf("%s étape %d (%s) : champ inconnu %q", tp.Key, i+1, a.Type, k)
					continue
				}
				if f.Kind == "select" {
					okv := false
					for _, o := range f.Options {
						if o.Value == v {
							okv = true
						}
					}
					if !okv {
						t.Errorf("%s étape %d (%s) : valeur %q invalide pour %s", tp.Key, i+1, a.Type, v, k)
					}
				}
			}
		}
		if _, err := parseFlow(tp.Shortcut.Actions); err != nil {
			t.Errorf("%s : blocs mal formés : %v", tp.Key, err)
		}
		for _, tr := range tp.Shortcut.Triggers {
			if _, ok := triggerLabels[tr.Type]; !ok {
				t.Errorf("%s : déclencheur inconnu %q", tp.Key, tr.Type)
			}
		}
	}
}
