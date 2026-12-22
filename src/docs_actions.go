package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const catDocs = "PDF et documents"

var nameField = Field{Key: "name", Label: "Nom du fichier créé (vide = automatique)", Kind: "text", Template: true,
	Help: "Vide : le nom du (premier) fichier. Pour le choisir au moment voulu : placer avant l'étape « Demander un nom de fichier » et écrire ici {{nom}}."}
var folderField = Field{Key: "folder", Label: "Dossier (vide = à côté de l'original)", Kind: "text", Template: true}

var catalogDocs = []ActionDef{
	{Type: "ask_filename", Name: "Demander un nom de fichier", Category: catDocs, Glyph: "edit",
		Description: "Ouvre une petite fenêtre pour choisir le nom du fichier à créer. Laissé vide : le nom du fichier d'origine (le premier s'il y en a plusieurs). À ranger dans une variable (ex. nom) pour l'utiliser plus bas.",
		Produces:    true, Summary: "« {prompt} »",
		Fields: []Field{
			{Key: "prompt", Label: "Question", Kind: "text", Template: true, Default: "Nom du fichier (vide = garder le nom d'origine) :"},
			{Key: "from", Label: "Fichier(s) d'origine", Kind: "text", Template: true, Default: "{{entrée}}"},
		}},
	{Type: "pdf_from_images", Name: "Images → PDF", Category: catDocs, Glyph: "document",
		Description: "Crée un seul PDF avec une page par image (JPEG, PNG…), dans l'ordre. Les photos de téléphone sont remises droites. Le chemin du PDF devient le résultat.",
		Produces:    true, Summary: "{pagesize}",
		Fields: []Field{
			{Key: "path", Label: "Images, une par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
			{Key: "pagesize", Label: "Pages", Kind: "select", Default: "a4", Options: opts("a4", "Format A4, image centrée", "image", "Taille de chaque image")},
			{Key: "sort", Label: "Trier par nom de fichier", Kind: "bool", Default: "true"},
			nameField, folderField,
		}},
	{Type: "pdf_merge", Name: "Assembler des PDF", Category: catDocs, Glyph: "document",
		Description: "Réunit plusieurs PDF (et images) en un seul PDF, dans l'ordre. Le chemin du PDF devient le résultat.",
		Produces:    true, Summary: "{name}",
		Fields: []Field{
			{Key: "path", Label: "PDF ou images, un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
			{Key: "sort", Label: "Trier par nom de fichier", Kind: "bool", Default: "true"},
			nameField, folderField,
		}},
	{Type: "pdf_split", Name: "Séparer les pages d'un PDF", Category: catDocs, Glyph: "document",
		Description: "Un PDF par page, dans un dossier « (pages) » à côté. Toutes les pages, ou seulement celles indiquées. La liste des fichiers devient le résultat.",
		Produces:    true, Summary: "{path} {pages}",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "pages", Label: "Pages à garder (vide = toutes)", Kind: "text", Template: true, Placeholder: "1-3, 5, 8-", Help: "« 1-3, 5 » ; « 4- » jusqu'à la fin ; « l » pour la dernière."},
		}},
	{Type: "pdf_compress", Name: "Alléger un PDF", Category: catDocs, Glyph: "download",
		Description: "Crée une copie plus légère : les images (scans, photos) sont ramenées à une définition raisonnable, le texte reste net. L'original ne bouge pas. Le chemin de la copie devient le résultat, et le gain est dans {{gain}}.",
		Produces:    true, Summary: "{level}",
		Fields: []Field{
			{Key: "path", Label: "PDF, un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
			{Key: "level", Label: "Allègement", Kind: "select", Default: "medium", Options: opts(
				"light", "Léger : qualité d'impression", "medium", "Équilibré : lecture à l'écran, envoi par mail", "strong", "Fort : le plus petit possible")},
			nameField, folderField,
		}},
	{Type: "pdf_pages", Name: "Extraire des pages d'un PDF", Category: catDocs, Glyph: "document",
		Description: "Garde seulement certaines pages dans un nouveau PDF (l'original ne bouge pas).",
		Produces:    true, Summary: "pages {pages}",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "pages", Label: "Pages", Kind: "text", Template: true, Default: "1", Placeholder: "1-3, 5, 8-", Help: "« 1-3, 5 » ; « 4- » jusqu'à la fin ; « l » pour la dernière."},
			nameField, folderField,
		}},
	{Type: "pdf_rotate", Name: "Pivoter un PDF", Category: catDocs, Glyph: "refresh",
		Description: "Tourne les pages d'un PDF (copie à côté de l'original).", Produces: true, Summary: "{angle}°",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "angle", Label: "Rotation", Kind: "select", Default: "90", Options: opts("90", "90° à droite", "180", "180°", "270", "90° à gauche")},
			{Key: "pages", Label: "Pages (vide = toutes)", Kind: "text", Template: true},
		}},
	{Type: "pdf_protect", Name: "Protéger un PDF par mot de passe", Category: catDocs, Glyph: "lock",
		Description: "Crée une copie qui demande un mot de passe à l'ouverture (chiffrement AES 256).", Produces: true, Summary: "{path}",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "password", Label: "Mot de passe", Kind: "text", Template: true, Help: "Astuce : une étape « Demander » juste avant (variable mdp), puis {{mdp}} ici."},
		}},
	{Type: "pdf_watermark", Name: "Filigrane sur un PDF", Category: catDocs, Glyph: "document",
		Description: "Écrit un texte en travers de chaque page (copie). Idéal pour les copies de pièces d'identité : « Document destiné à … ».",
		Produces:    true, Summary: "« {text} »",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "COPIE"},
		}},
	{Type: "pdf_count", Name: "Nombre de pages d'un PDF", Category: catDocs, Glyph: "document",
		Description: "Le nombre de pages devient le résultat.", Produces: true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"}}},
	{Type: "pdf_to_images", Name: "PDF → images", Category: catDocs, Glyph: "camera",
		Description: "Une image par page, dans un dossier « (images) » à côté du PDF (moteur PDF de Windows).",
		Produces:    true, Summary: "en {format}",
		Fields: []Field{
			{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "format", Label: "Format", Kind: "select", Default: "jpeg", Options: opts("jpeg", "JPEG", "png", "PNG")},
			{Key: "quality", Label: "Définition", Kind: "select", Default: "2", Options: opts("1.5", "Normale (écran)", "2", "Bonne", "3", "Haute (impression)")},
		}},
	{Type: "pdf_text", Name: "Lire le texte d'un PDF", Category: catDocs, Glyph: "search",
		Description: "Lit le texte de chaque page, même d'un PDF scanné (reconnaissance de Windows, hors ligne). Le texte devient le résultat.",
		Produces:    true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "PDF", Kind: "text", Template: true, Default: "{{entrée}}"}}},
	{Type: "office_to_pdf", Name: "Word, Excel, PowerPoint → PDF", Category: catDocs, Glyph: "document",
		Description: "Convertit en PDF avec Microsoft Office, ONLYOFFICE ou LibreOffice (le premier trouvé sur le PC). Un PDF par fichier, à côté de l'original.",
		Produces:    true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Documents, un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"}}},
	{Type: "docx_text", Name: "Lire le texte d'un document Word", Category: catDocs, Glyph: "document",
		Description: "Le texte d'un fichier .docx devient le résultat (sans avoir besoin de Word).", Produces: true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Document .docx", Kind: "text", Template: true, Default: "{{entrée}}"}}},
	{Type: "text_to_docx", Name: "Créer un document Word", Category: catDocs, Glyph: "edit",
		Description: "Crée un fichier .docx avec un texte (un paragraphe par ligne). Le chemin devient le résultat.", Produces: true, Summary: "{name}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "name", Label: "Nom du fichier", Kind: "text", Template: true, Default: "Document {{date-iso}}"},
			{Key: "folder", Label: "Dossier", Kind: "text", Template: true, Default: "{{documents}}"},
		}},
	{Type: "table_convert", Name: "Convertir un tableau (CSV ↔ Excel)", Category: catDocs, Glyph: "document",
		Description: "CSV vers Excel (.xlsx) ou Excel vers CSV (lisible par Excel en français). Copie à côté de l'original ; le chemin devient le résultat.",
		Produces:    true, Summary: "en {to}",
		Fields: []Field{
			{Key: "path", Label: "Fichier(s), un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
			{Key: "to", Label: "Vers", Kind: "select", Default: "auto", Options: opts("auto", "L'autre format (CSV ↔ Excel)", "xlsx", "Excel (.xlsx)", "csv", "CSV")},
			{Key: "sheet", Label: "Feuille Excel (vide = la première)", Kind: "text", Template: true},
		}},
	{Type: "table_read", Name: "Lire un tableau (CSV ou Excel)", Category: catDocs, Glyph: "document",
		Description: "Le contenu devient le résultat : une ligne par rangée (à utiliser avec « Répéter avec chaque élément »), ou une seule colonne, ou une cellule.",
		Produces:    true, Summary: "{what}",
		Fields: []Field{
			{Key: "path", Label: "Fichier", Kind: "text", Template: true, Default: "{{entrée}}"},
			{Key: "what", Label: "Lire", Kind: "select", Default: "rows", Options: opts("rows", "Toutes les rangées (colonnes séparées par « ; »)", "column", "Une colonne", "cell", "Une cellule")},
			{Key: "ref", Label: "Colonne (A, B…) ou cellule (B3)", Kind: "text", Template: true, Default: "A"},
			{Key: "header", Label: "Ignorer la première ligne (titres)", Kind: "bool", Default: "false"},
			{Key: "sheet", Label: "Feuille Excel (vide = la première)", Kind: "text", Template: true},
		}},
	{Type: "url_clean", Name: "Nettoyer un lien", Category: catText, Glyph: "link",
		Description: "Retire les paramètres de pistage des liens (utm_, fbclid, si…) : plus courts et plus discrets à partager.",
		Produces:    true, Summary: "{text}",
		Fields: []Field{{Key: "text", Label: "Texte ou lien", Kind: "text", Template: true, Default: "{{presse-papier}}"}}},
}

// paths retourne la liste des fichiers d'un champ, triée par nom si demandé.
func pathsField(v string, sorted bool) []string {
	l := pathList(v)
	if sorted {
		sort.SliceStable(l, func(i, j int) bool { return naturalLess(filepath.Base(l[i]), filepath.Base(l[j])) })
	}
	return l
}

func needFile(p, what string) error {
	if p == "" {
		return fmt.Errorf("aucun %s indiqué", what)
	}
	if _, err := os.Stat(p); err != nil {
		return fmt.Errorf("introuvable : %s", p)
	}
	return nil
}

func (e *Engine) execDocs(a Action, def *ActionDef, rc *runCtx) (string, error) {
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	first := func(k string) string {
		if l := pathList(val(k)); len(l) > 0 {
			return l[0]
		}
		return ""
	}
	switch a.Type {
	case "ask_filename":
		def := ""
		if f := first("from"); f != "" {
			def = stem(f)
		}
		v, ok, err := plat.Ask(rc.ctx, val("prompt"), def)
		if err != nil {
			return "", err
		}
		if !ok && v == "" && def == "" {
			return "", errStopped
		}
		if v = strings.TrimSpace(v); v == "" {
			v = def
		}
		return sanitizeFilename(v), nil

	case "pdf_from_images", "pdf_merge":
		list := pathsField(val("path"), boolParam(a.Params, def, "sort"))
		if len(list) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		for _, p := range list {
			if err := needFile(p, "fichier"); err != nil {
				return "", err
			}
		}
		out := outPath(list[0], val("name"), val("folder"), ".pdf", "")
		var err error
		if a.Type == "pdf_from_images" {
			for _, p := range list {
				if !isImageFile(p) {
					return "", fmt.Errorf("%s n'est pas une image", filepath.Base(p))
				}
			}
			err = imagesToPDF(list, out, raw("pagesize"))
		} else {
			err = mergePDF(list, out)
		}
		if err != nil {
			_ = os.Remove(out)
			return "", fmt.Errorf("création du PDF impossible : %v", err)
		}
		return out, nil

	case "pdf_split":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		var sel []string
		if ps := strings.TrimSpace(val("pages")); ps != "" {
			var err error
			if sel, err = pageSelection(ps); err != nil {
				return "", err
			}
		}
		l, err := splitPDF(p, sel)
		if err != nil {
			return "", fmt.Errorf("séparation impossible : %v", err)
		}
		return strings.Join(l, "\n"), nil

	case "pdf_compress":
		list := pathList(val("path"))
		if len(list) == 0 {
			return "", errors.New("aucun PDF indiqué")
		}
		var outs []string
		var before, after int64
		for _, p := range list {
			if err := needFile(p, "PDF"); err != nil {
				return "", err
			}
			if !isPDF(p) {
				return "", fmt.Errorf("%s n'est pas un PDF", filepath.Base(p))
			}
			name := ""
			if len(list) == 1 {
				name = val("name")
			}
			out := outPath(p, name, val("folder"), ".pdf", " (allégé)")
			b, a, err := compressPDF(p, out, raw("level"))
			if err != nil {
				return "", fmt.Errorf("%s : allègement impossible : %v", filepath.Base(p), err)
			}
			before, after = before+b, after+a
			if a >= b { // rien à gagner : l'original est le résultat
				out = p
			}
			outs = append(outs, out)
		}
		gain := T("déjà léger : rien à gagner")
		if after < before && before > 0 {
			gain = fmt.Sprintf("%s → %s (−%d %%)", humanSize(before), humanSize(after), (before-after)*100/before)
		}
		rc.vars["gain"] = gain
		return strings.Join(outs, "\n"), nil

	case "pdf_pages":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		sel, err := pageSelection(val("pages"))
		if err != nil {
			return "", err
		}
		out := outPath(p, val("name"), val("folder"), ".pdf", " (pages "+strings.ReplaceAll(strings.TrimSpace(val("pages")), " ", "")+")")
		if err := pdfTrim(p, out, sel); err != nil {
			_ = os.Remove(out)
			return "", fmt.Errorf("extraction impossible : %v", err)
		}
		return out, nil

	case "pdf_rotate":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		var sel []string
		if s := strings.TrimSpace(val("pages")); s != "" {
			var err error
			if sel, err = pageSelection(s); err != nil {
				return "", err
			}
		}
		deg, _ := strconv.Atoi(raw("angle"))
		out := outPath(p, "", "", ".pdf", " (pivoté)")
		if err := pdfRotate(p, out, deg, sel); err != nil {
			_ = os.Remove(out)
			return "", fmt.Errorf("rotation impossible : %v", err)
		}
		return out, nil

	case "pdf_protect":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		out := outPath(p, "", "", ".pdf", " (protégé)")
		if err := protectPDF(p, out, val("password")); err != nil {
			_ = os.Remove(out)
			return "", fmt.Errorf("protection impossible : %v", err)
		}
		return out, nil

	case "pdf_watermark":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		out := outPath(p, "", "", ".pdf", " (filigrane)")
		if err := watermarkPDF(p, out, val("text")); err != nil {
			_ = os.Remove(out)
			return "", fmt.Errorf("filigrane impossible : %v", err)
		}
		return out, nil

	case "pdf_count":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		n, err := pdfPageCount(p)
		return strconv.Itoa(n), err

	case "pdf_to_images":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		dir := uniquePath(filepath.Dir(p), stem(p)+" (images)")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		scale, _ := strconv.ParseFloat(raw("quality"), 64)
		l, err := plat.PDFRender(p, dir, raw("format"), scale)
		if err != nil {
			return "", err
		}
		return strings.Join(l, "\n"), nil

	case "pdf_text":
		p := first("path")
		if err := needFile(p, "PDF"); err != nil {
			return "", err
		}
		return plat.PDFText(p)

	case "office_to_pdf":
		var outs []string
		for _, p := range pathList(val("path")) {
			if err := needFile(p, "document"); err != nil {
				return strings.Join(outs, "\n"), err
			}
			if isPDF(p) {
				outs = append(outs, p)
				continue
			}
			out := outPath(p, "", "", ".pdf", "")
			if err := plat.OfficeToPDF(p, out); err != nil {
				return strings.Join(outs, "\n"), err
			}
			outs = append(outs, out)
		}
		if len(outs) == 0 {
			return "", errors.New("aucun document indiqué")
		}
		return strings.Join(outs, "\n"), nil

	case "docx_text":
		p := first("path")
		if err := needFile(p, "document"); err != nil {
			return "", err
		}
		return docxText(p)

	case "text_to_docx":
		name := strings.TrimSpace(val("name"))
		if name == "" {
			name = "Document"
		}
		dir := cleanPath(val("folder"))
		if dir == "" {
			dir = plat.KnownFolder("documents")
		}
		_ = os.MkdirAll(dir, 0o755)
		out := uniquePath(dir, sanitizeFilename(strings.TrimSuffix(name, ".docx"))+".docx")
		return out, writeDOCX(out, val("text"))

	case "table_convert":
		var outs []string
		for _, p := range pathList(val("path")) {
			if err := needFile(p, "fichier"); err != nil {
				return strings.Join(outs, "\n"), err
			}
			rows, err := readTable(p, val("sheet"))
			if err != nil {
				return strings.Join(outs, "\n"), err
			}
			to := raw("to")
			if to == "auto" || to == "" {
				to = "xlsx"
				if ext := strings.ToLower(filepath.Ext(p)); ext == ".xlsx" || ext == ".xlsm" {
					to = "csv"
				}
			}
			if to == "csv" {
				out := outPath(p, "", "", ".csv", "")
				if err := os.WriteFile(out, writeCSV(rows), 0o644); err != nil {
					return "", err
				}
				outs = append(outs, out)
			} else {
				out := outPath(p, "", "", ".xlsx", "")
				if err := writeXLSX(out, rows, stem(p)); err != nil {
					return "", err
				}
				outs = append(outs, out)
			}
		}
		if len(outs) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		return strings.Join(outs, "\n"), nil

	case "table_read":
		p := first("path")
		if err := needFile(p, "fichier"); err != nil {
			return "", err
		}
		rows, err := readTable(p, val("sheet"))
		if err != nil {
			return "", err
		}
		if boolParam(a.Params, def, "header") && len(rows) > 0 {
			rows = rows[1:]
		}
		ref := strings.ToUpper(strings.TrimSpace(val("ref")))
		cell := func(r, c int) string {
			if r >= 0 && r < len(rows) && c >= 0 && c < len(rows[r]) {
				return rows[r][c]
			}
			return ""
		}
		switch raw("what") {
		case "column":
			c := colIndex(ref)
			if c < 0 {
				return "", fmt.Errorf("colonne « %s » invalide (A, B, C…)", ref)
			}
			var out []string
			for r := range rows {
				out = append(out, cell(r, c))
			}
			return strings.TrimRight(strings.Join(out, "\n"), "\n"), nil
		case "cell":
			c := colIndex(ref)
			n, err := strconv.Atoi(strings.TrimLeft(ref, "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
			if c < 0 || err != nil || n < 1 {
				return "", fmt.Errorf("cellule « %s » invalide (exemple : B3)", ref)
			}
			if boolParam(a.Params, def, "header") {
				n-- // la première ligne a été retirée
			}
			return cell(n-1, c), nil
		}
		var out []string
		for _, r := range rows {
			out = append(out, strings.Join(r, " ; "))
		}
		return strings.Join(out, "\n"), nil

	case "qr_show":
		if e.showQR == nil {
			return "", errors.New("QR code indisponible")
		}
		m, _ := strconv.Atoi(strings.TrimSpace(raw("minutes")))
		return e.showQR(raw("what"), val("text"), val("path"), m)

	case "lan_share":
		if e.lanShare == nil {
			return "", errors.New("partage réseau indisponible")
		}
		return e.lanShare(val("path"))

	case "url_clean":
		return cleanURLs(val("text")), nil
	}
	return e.execSystem(a, def, rc)
}
