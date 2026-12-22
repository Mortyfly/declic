package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ---------------------------------------------------------------------------
// PDF et documents : PDF (pdfcpu, pur Go), Word et Excel lus et écrits
// directement, conversions Office via Word/Excel/PowerPoint ou LibreOffice.

func init() {
	model.ConfigPath = "disable" // pdfcpu n'écrit aucun fichier de réglages
}

func pdfConf() *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.ValidationMode = model.ValidationRelaxed
	return c
}

// outPath choisit le fichier de sortie : nom donné (sinon celui du premier
// fichier + suffixe), dossier donné (sinon celui du premier fichier), jamais
// d'écrasement.
func outPath(first, name, folder, ext, suffix string) string {
	name = strings.TrimSpace(name)
	if strings.EqualFold(filepath.Ext(name), ext) {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if name != "" {
		name = sanitizeFilename(name)
	} else {
		name = strings.TrimSuffix(filepath.Base(first), filepath.Ext(first)) + suffix
	}
	dir := cleanPath(folder)
	if dir == "" {
		dir = filepath.Dir(first)
	}
	_ = os.MkdirAll(dir, 0o755)
	return uniquePath(dir, name+ext)
}

func stem(p string) string { return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) }

func isPDF(p string) bool { return strings.EqualFold(filepath.Ext(p), ".pdf") }

// natural trie « page 2 » avant « page 10 ».
func naturalLess(a, b string) bool {
	re := regexp.MustCompile(`\d+|\D+`)
	x, y := re.FindAllString(strings.ToLower(a), -1), re.FindAllString(strings.ToLower(b), -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		nx, ex := strconv.Atoi(x[i])
		ny, ey := strconv.Atoi(y[i])
		if ex == nil && ey == nil {
			return nx < ny
		}
		return x[i] < y[i]
	}
	return len(x) < len(y)
}

// imageForPDF prépare une image : remise droite (photos d'iPhone), réduite
// si elle est énorme, au format JPEG ou PNG que pdfcpu sait intégrer.
func imageForPDF(p, tmp string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("image introuvable : %s", p)
	}
	img, format, err := decodeImage(b)
	if err != nil {
		return "", fmt.Errorf("%s : %v", filepath.Base(p), err)
	}
	orient := 1
	if format == "jpeg" {
		orient = exifOrientation(b)
	}
	big := img.Bounds().Dx() > 3000 || img.Bounds().Dy() > 3000
	if (format == "jpeg" || format == "png") && orient == 1 && !big {
		return p, nil
	}
	img = applyOrientation(img, orient)
	img = resizeImage(img, 3000, 3000)
	out := filepath.Join(tmp, newID()+".jpg")
	target := "jpeg"
	if format == "png" || format == "gif" || format == "webp" {
		out, target = filepath.Join(tmp, newID()+".png"), "png"
	}
	return out, saveImage(img, out, target, 88)
}

func pdfTmpDir() (string, func()) {
	d, err := os.MkdirTemp("", "declic-pdf-")
	if err != nil {
		d = filepath.Join(dataDir(), "tmp")
		_ = os.MkdirAll(d, 0o700)
		return d, func() {}
	}
	return d, func() { _ = os.RemoveAll(d) }
}

// imagesToPDF : un PDF, une page par image, dans l'ordre donné.
func imagesToPDF(paths []string, out, pageSize string) error {
	tmp, done := pdfTmpDir()
	defer done()
	var imgs []string
	for _, p := range paths {
		q, err := imageForPDF(p, tmp)
		if err != nil {
			return err
		}
		imgs = append(imgs, q)
	}
	imp := pdfcpu.DefaultImportConfig()
	if pageSize == "a4" {
		imp.PageDim = types.PaperSize["A4"]
		imp.PageSize = "A4"
		imp.UserDim = true
		imp.Pos = types.Center
		imp.Scale = 0.94
	} // sinon « full » : chaque page a la taille de son image
	return api.ImportImagesFile(imgs, out, imp, pdfConf())
}

// mergePDF assemble des PDF et des images (converties en pages) dans l'ordre.
func mergePDF(paths []string, out string) error {
	tmp, done := pdfTmpDir()
	defer done()
	var parts []string
	for _, p := range paths {
		switch {
		case isPDF(p):
			parts = append(parts, p)
		case isImageFile(p):
			q := filepath.Join(tmp, newID()+".pdf")
			if err := imagesToPDF([]string{p}, q, "image"); err != nil {
				return err
			}
			parts = append(parts, q)
		default:
			return fmt.Errorf("%s n'est ni un PDF ni une image", filepath.Base(p))
		}
	}
	if len(parts) == 1 {
		return copyFile(parts[0], out)
	}
	return api.MergeCreateFile(parts, out, false, pdfConf())
}

// splitPDF : un fichier par page. sel vide : toutes les pages ; sinon
// seulement celles choisies (« 1-3 », « 5 »…), chacune sous son vrai numéro.
func splitPDF(p string, sel []string) ([]string, error) {
	total, err := api.PageCountFile(p)
	if err != nil {
		return nil, err
	}
	keep := map[int]bool{}
	if len(sel) > 0 {
		if keep, err = api.PagesForPageSelection(total, sel, true, true); err != nil {
			return nil, err
		}
		any := false
		for _, on := range keep {
			any = any || on
		}
		if !any {
			return nil, fmt.Errorf(T("aucune de ces pages n'existe : le PDF en a %d"), total)
		}
	}
	dir := uniquePath(filepath.Dir(p), stem(p)+" (pages)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if len(sel) > 0 {
		var out []string
		for n := 1; n <= total; n++ {
			if !keep[n] {
				continue
			}
			dst := filepath.Join(dir, fmt.Sprintf("%s - page %d.pdf", stem(p), n))
			if err := api.TrimFile(p, dst, []string{strconv.Itoa(n)}, pdfConf()); err != nil {
				return nil, err
			}
			out = append(out, dst)
		}
		return out, nil
	}
	if err := api.SplitFile(p, dir, 1, pdfConf()); err != nil {
		return nil, err
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	var out []string
	for i, n := range names {
		dst := filepath.Join(dir, fmt.Sprintf("%s - page %d.pdf", stem(p), i+1))
		if err := os.Rename(filepath.Join(dir, n), dst); err != nil {
			dst = filepath.Join(dir, n)
		}
		out = append(out, dst)
	}
	return out, nil
}

// pageSelection accepte « 1-3, 5 », « 2- », « dernière ».
func pageSelection(s string) ([]string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(" ", "", ";", ",", "à", "-", "dernière", "l", "derniere", "l").Replace(s)
	if s == "" {
		return nil, errors.New("pages à indiquer, par exemple 1-3, 5")
	}
	sel, err := api.ParsePageSelection(s)
	if err != nil {
		return nil, fmt.Errorf("pages « %s » incompréhensibles (exemple : 1-3, 5)", s)
	}
	return sel, nil
}

func pdfPageCount(p string) (int, error) {
	n, err := api.PageCountFile(p)
	if err != nil {
		return 0, fmt.Errorf("PDF illisible : %v", err)
	}
	return n, nil
}

func watermarkPDF(p, out, text string) error {
	desc := "font:Helvetica, points:48, rot:45, opacity:0.25, scale:0.8 rel, color:0.5 0.5 0.5"
	wm, err := api.TextWatermark(text, desc, true, false, types.POINTS)
	if err != nil {
		return err
	}
	return api.AddWatermarksFile(p, out, nil, wm, pdfConf())
}

func protectPDF(p, out, password string) error {
	if strings.TrimSpace(password) == "" {
		return errors.New("mot de passe vide")
	}
	conf := model.NewAESConfiguration(password, password, 256)
	conf.ValidationMode = model.ValidationRelaxed
	return api.EncryptFile(p, out, conf)
}

// ---------------------------------------------------------------------------
// Excel (.xlsx) et CSV

// readCSV devine le séparateur (; , tab) et l'encodage (UTF-8 ou Windows-1252).
func readCSV(b []byte) ([][]string, error) {
	b = bytes.TrimPrefix(b, []byte("\uFEFF"))
	if !utf8.Valid(b) {
		b = []byte(decodeCP1252(b))
	}
	first := string(b)
	if i := strings.IndexAny(first, "\r\n"); i >= 0 {
		first = first[:i]
	}
	sep := ';'
	best := strings.Count(first, ";")
	if n := strings.Count(first, ","); n > best {
		sep, best = ',', n
	}
	if n := strings.Count(first, "\t"); n > best {
		sep = '\t'
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r.ReadAll()
}

var cp1252 = map[byte]rune{0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡', 0x88: 'ˆ', 0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—', 0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ'}

func decodeCP1252(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if r, ok := cp1252[c]; ok {
			sb.WriteRune(r)
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

func writeCSV(rows [][]string) []byte {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF") // Excel français : accents et « ; »
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	_ = w.WriteAll(rows)
	return buf.Bytes()
}

func colIndex(ref string) int {
	n := 0
	for _, r := range ref {
		if r >= 'A' && r <= 'Z' {
			n = n*26 + int(r-'A'+1)
		} else if r >= 'a' && r <= 'z' {
			n = n*26 + int(r-'a'+1)
		} else {
			break
		}
	}
	return n - 1
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func zipFile(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, name) {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 200<<20))
		}
	}
	return nil, os.ErrNotExist
}

// readXLSX lit une feuille (la première, ou celle nommée) d'un classeur Excel.
func readXLSX(p, sheet string) ([][]string, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("classeur Excel illisible : %v", err)
	}
	defer zr.Close()
	// Feuilles et leurs fichiers
	type sh struct{ Name, RID string }
	var sheets []sh
	if b, err := zipFile(&zr.Reader, "xl/workbook.xml"); err == nil {
		d := xml.NewDecoder(bytes.NewReader(b))
		for tok, err := d.Token(); err == nil; tok, err = d.Token() {
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
				var s sh
				for _, a := range se.Attr {
					if a.Name.Local == "name" {
						s.Name = a.Value
					}
					if a.Name.Local == "id" {
						s.RID = a.Value
					}
				}
				sheets = append(sheets, s)
			}
		}
	}
	targets := map[string]string{}
	if b, err := zipFile(&zr.Reader, "xl/_rels/workbook.xml.rels"); err == nil {
		d := xml.NewDecoder(bytes.NewReader(b))
		for tok, err := d.Token(); err == nil; tok, err = d.Token() {
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
				var id, target string
				for _, a := range se.Attr {
					if a.Name.Local == "Id" {
						id = a.Value
					}
					if a.Name.Local == "Target" {
						target = a.Value
					}
				}
				target = strings.TrimPrefix(target, "/xl/")
				targets[id] = "xl/" + strings.TrimPrefix(target, "/")
			}
		}
	}
	path := "xl/worksheets/sheet1.xml"
	if len(sheets) > 0 {
		pick := sheets[0]
		for _, s := range sheets {
			if sheet != "" && strings.EqualFold(s.Name, strings.TrimSpace(sheet)) {
				pick = s
			}
		}
		if t := targets[pick.RID]; t != "" {
			path = t
		}
	}
	// Textes partagés
	var shared []string
	if b, err := zipFile(&zr.Reader, "xl/sharedStrings.xml"); err == nil {
		d := xml.NewDecoder(bytes.NewReader(b))
		var cur strings.Builder
		in, inT := false, false
		for tok, err := d.Token(); err == nil; tok, err = d.Token() {
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "si" {
					in = true
					cur.Reset()
				} else if t.Name.Local == "t" && in {
					inT = true
				} else if t.Name.Local == "rPh" {
					in = false // indications phonétiques : ignorées
				}
			case xml.EndElement:
				if t.Name.Local == "si" {
					shared = append(shared, cur.String())
					in = false
				} else if t.Name.Local == "t" {
					inT = false
				} else if t.Name.Local == "rPh" {
					in = true
				}
			case xml.CharData:
				if in && inT {
					cur.Write(t)
				}
			}
		}
	}
	b, err := zipFile(&zr.Reader, path)
	if err != nil {
		return nil, errors.New("feuille introuvable dans le classeur")
	}
	var rows [][]string
	d := xml.NewDecoder(bytes.NewReader(b))
	var row []string
	var col int
	var typ string
	var val strings.Builder
	inV := false
	for tok, err := d.Token(); err == nil; tok, err = d.Token() {
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row = nil
				col = 0
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						if n, err := strconv.Atoi(a.Value); err == nil {
							for len(rows) < n-1 {
								rows = append(rows, nil) // lignes vides sautées
							}
						}
					}
				}
			case "c":
				typ = ""
				val.Reset()
				for _, a := range t.Attr {
					if a.Name.Local == "r" {
						col = colIndex(a.Value)
					}
					if a.Name.Local == "t" {
						typ = a.Value
					}
				}
			case "v", "t":
				inV = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				inV = false
			case "c":
				v := val.String()
				switch typ {
				case "s":
					if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
						v = shared[i]
					}
				case "b":
					v = map[string]string{"1": "VRAI", "0": "FAUX"}[v]
				}
				for len(row) < col {
					row = append(row, "")
				}
				if col < len(row) {
					row[col] = v
				} else {
					row = append(row, v)
				}
				col++
			case "row":
				rows = append(rows, row)
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
		}
	}
	return rows, nil
}

func xmlEsc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

var plainNumber = regexp.MustCompile(`^-?(0|[1-9]\d{0,14})([.,]\d+)?$`)

// writeXLSX crée un classeur d'une feuille ; les nombres restent des nombres.
func writeXLSX(p string, rows [][]string, sheetName string) error {
	if sheetName == "" {
		sheetName = "Feuille1"
	}
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for r, row := range rows {
		fmt.Fprintf(&sheet, `<row r="%d">`, r+1)
		for c, v := range row {
			ref := fmt.Sprintf("%s%d", colName(c), r+1)
			if v == "" {
				continue
			}
			if plainNumber.MatchString(v) {
				fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, strings.Replace(v, ",", ".", 1))
			} else {
				fmt.Fprintf(&sheet, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, xmlEsc(v))
			}
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	files := map[string]string{
		"[Content_Types].xml":        `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`,
		"_rels/.rels":                `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml":            `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + xmlEsc(sheetName) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
		"xl/styles.xml":              `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml":   sheet.String(),
	}
	return writeZipFiles(p, files)
}

func writeZipFiles(p string, files map[string]string) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names) // [Content_Types].xml en premier
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, files[n]); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return os.WriteFile(p, buf.Bytes(), 0o644)
}

func readTable(p, sheet string) ([][]string, error) {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".xlsx", ".xlsm":
		return readXLSX(p, sheet)
	case ".csv", ".txt", ".tsv":
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		return readCSV(b)
	case ".xls":
		return nil, errors.New("ancien format .xls : à ouvrir dans Excel et à enregistrer en .xlsx")
	}
	return nil, fmt.Errorf("%s n'est pas un tableau (CSV ou Excel .xlsx)", filepath.Base(p))
}

// ---------------------------------------------------------------------------
// Word (.docx)

func docxText(p string) (string, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return "", fmt.Errorf("document Word illisible : %v", err)
	}
	defer zr.Close()
	b, err := zipFile(&zr.Reader, "word/document.xml")
	if err != nil {
		return "", errors.New("ce fichier n'est pas un document Word .docx")
	}
	var out strings.Builder
	d := xml.NewDecoder(bytes.NewReader(b))
	inT := false
	for tok, err := d.Token(); err == nil; tok, err = d.Token() {
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inT = true
			case "tab":
				out.WriteString("\t")
			case "br", "cr":
				out.WriteString("\n")
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				out.WriteString("\n")
			case "tc":
				out.WriteString("\t")
			}
		case xml.CharData:
			if inT {
				out.Write(t)
			}
		}
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

func writeDOCX(p, text string) error {
	var body strings.Builder
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		body.WriteString(`<w:p><w:r><w:t xml:space="preserve">` + xmlEsc(para) + `</w:t></w:r></w:p>`)
	}
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"_rels/.rels":         `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
		"word/document.xml":   `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1417" w:right="1417" w:bottom="1417" w:left="1417" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`,
	}
	return writeZipFiles(p, files)
}

// ---------------------------------------------------------------------------
// Liens : retire les paramètres de pistage (utm_, fbclid, si…)

var urlInText = regexp.MustCompile(`https?://[^\s<>"']+`)

var trackingParams = regexp.MustCompile(`^(utm_.*|fbclid|gclid|gbraid|wbraid|dclid|msclkid|yclid|igshid|igsh|si|mc_cid|mc_eid|_hsenc|_hsmi|mkt_tok|ref_src|ref_url|spm|share_source|share_medium|xmt|vero_id|oly_anon_id|oly_enc_id|__s|s_cid|trk|trkCampaign|sc_campaign|sc_channel|feature|pp)$`)

func cleanURL(u string) string {
	trail := ""
	for strings.HasSuffix(u, ".") || strings.HasSuffix(u, ",") || strings.HasSuffix(u, ")") {
		trail = u[len(u)-1:] + trail
		u = u[:len(u)-1]
	}
	pu, err := url.Parse(u)
	if err != nil {
		return u + trail
	}
	q := pu.Query()
	changed := false
	for k := range q {
		if trackingParams.MatchString(k) && !(k == "feature" && !strings.Contains(pu.Host, "youtu")) && !(k == "pp" && !strings.Contains(pu.Host, "youtu")) {
			q.Del(k)
			changed = true
		}
	}
	if strings.Contains(pu.Host, "amazon.") {
		if i := strings.Index(pu.Path, "/ref="); i >= 0 {
			pu.Path = pu.Path[:i]
			changed = true
		}
	}
	if !changed {
		return u + trail
	}
	pu.RawQuery = q.Encode()
	return pu.String() + trail
}

func cleanURLs(text string) string {
	return urlInText.ReplaceAllStringFunc(text, cleanURL)
}

func pdfTrim(in, out string, sel []string) error { return api.TrimFile(in, out, sel, pdfConf()) }

func pdfRotate(in, out string, deg int, sel []string) error {
	return api.RotateFile(in, out, deg, sel, pdfConf())
}
