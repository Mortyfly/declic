package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/filter"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Alléger un PDF : ce qui pèse, ce sont presque toujours les images (scans,
// photos). Elles sont ramenées à une définition raisonnable et réencodées en
// JPEG ; le texte, les polices et les dessins vectoriels ne sont pas touchés.
// Le fichier est ensuite réécrit sans doublons, avec des tables compactes.

type pdfLevel struct {
	maxDim  int // plus grand côté d'une image, en pixels
	quality int // qualité JPEG
}

var pdfLevels = map[string]pdfLevel{
	"light":  {2340, 82}, // environ 200 points par pouce sur une page A4
	"medium": {1754, 68}, // environ 150
	"strong": {1240, 52}, // environ 100
}

// compressPDF écrit dans out une version allégée de in. Elle renvoie les
// tailles avant et après ; si rien n'est gagné, out n'est pas créé.
func compressPDF(in, out, level string) (before, after int64, err error) {
	lv, ok := pdfLevels[level]
	if !ok {
		lv = pdfLevels["medium"]
	}
	st, err := os.Stat(in)
	if err != nil {
		return 0, 0, err
	}
	before = st.Size()
	f, err := os.Open(in)
	if err != nil {
		return before, 0, err
	}
	conf := pdfConf()
	conf.Cmd = model.OPTIMIZE
	conf.Optimize = true
	ctx, err := api.ReadValidateAndOptimize(f, conf)
	f.Close()
	if err != nil {
		return before, 0, err
	}
	if ctx.Encrypt != nil || ctx.E != nil {
		return before, 0, fmt.Errorf("%s", T("PDF protégé par un mot de passe : à déverrouiller d'abord"))
	}
	shrinkPDFImages(ctx, lv)
	tmp := out + ".tmp"
	if err := api.WriteContextFile(ctx, tmp); err != nil {
		_ = os.Remove(tmp)
		return before, 0, err
	}
	// Le résultat doit rester un PDF lisible, avec le même nombre de pages.
	n0, _ := api.PageCountFile(in)
	n1, err := api.PageCountFile(tmp)
	if err != nil || n1 != n0 {
		_ = os.Remove(tmp)
		return before, 0, fmt.Errorf("%s", T("le PDF allégé n'est pas valide : original conservé"))
	}
	st, err = os.Stat(tmp)
	if err != nil {
		return before, 0, err
	}
	after = st.Size()
	if after >= before-before/50 { // moins de 2 % de gagné : inutile
		_ = os.Remove(tmp)
		return before, before, nil
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return before, 0, err
	}
	return before, after, nil
}

// shrinkPDFImages réencode les images qui peuvent l'être sans risque.
// Celles qu'on ne sait pas traiter à coup sûr (masques, couleurs indexées,
// CMJN, JPEG 2000, fax…) restent telles quelles.
func shrinkPDFImages(ctx *model.Context, lv pdfLevel) int {
	// Les masques de transparence restent intacts (le JPEG y laisserait des halos).
	masks := map[int]bool{}
	for _, e := range ctx.Table {
		if e == nil || e.Free {
			continue
		}
		if sd, ok := e.Object.(types.StreamDict); ok {
			for _, k := range []string{"SMask", "Mask"} {
				if ir := sd.IndirectRefEntry(k); ir != nil {
					masks[ir.ObjectNumber.Value()] = true
				}
			}
		}
	}
	done := 0
	for nr, e := range ctx.Table {
		if e == nil || e.Free || masks[nr] {
			continue
		}
		sd, ok := e.Object.(types.StreamDict)
		if !ok {
			continue
		}
		if st := sd.Dict.NameEntry("Subtype"); st == nil || *st != "Image" {
			continue
		}
		if nsd, ok := shrinkPDFImage(ctx, sd, lv); ok {
			e.Object = nsd
			done++
		}
	}
	return done
}

func shrinkPDFImage(ctx *model.Context, sd types.StreamDict, lv pdfLevel) (out types.StreamDict, ok bool) {
	defer func() { // une image tordue ne doit jamais faire échouer tout le PDF
		if recover() != nil {
			ok = false
		}
	}()
	d := sd.Dict
	if b := d.BooleanEntry("ImageMask"); b != nil && *b {
		return sd, false
	}
	if _, has := d.Find("Mask"); has { // transparence par couleur : les valeurs exactes comptent
		return sd, false
	}
	if _, has := d.Find("Decode"); has {
		return sd, false
	}
	w, h, bpc := d.IntEntry("Width"), d.IntEntry("Height"), d.IntEntry("BitsPerComponent")
	if w == nil || h == nil || bpc == nil || *bpc != 8 || *w < 1 || *h < 1 || *w > 30000 || *h > 30000 {
		return sd, false
	}
	comps := pdfColorComps(ctx, d)
	if comps != 1 && comps != 3 {
		return sd, false
	}
	if len(sd.FilterPipeline) > 1 {
		return sd, false
	}
	wasJPEG := false
	var img image.Image
	switch {
	case len(sd.FilterPipeline) == 1 && sd.FilterPipeline[0].Name == filter.DCT:
		wasJPEG = true
		if len(sd.Raw) == 0 {
			return sd, false
		}
		im, err := jpeg.Decode(bytes.NewReader(sd.Raw))
		if err != nil {
			return sd, false
		}
		switch im.(type) {
		case *image.Gray:
			if comps != 1 {
				return sd, false
			}
		case *image.YCbCr:
			if comps != 3 {
				return sd, false
			}
		default: // CMJN et autres : non
			return sd, false
		}
		img = im
	case len(sd.FilterPipeline) == 0 || sd.FilterPipeline[0].Name == filter.Flate:
		if len(sd.Content) == 0 {
			if err := sd.Decode(); err != nil {
				return sd, false
			}
		}
		px := sd.Content
		if len(px) < *w**h*comps {
			return sd, false
		}
		if comps == 1 {
			g := image.NewGray(image.Rect(0, 0, *w, *h))
			copy(g.Pix, px[:*w**h])
			img = g
		} else {
			rgba := image.NewRGBA(image.Rect(0, 0, *w, *h))
			for i, j := 0, 0; i < *w**h; i, j = i+1, j+3 {
				rgba.Pix[4*i], rgba.Pix[4*i+1], rgba.Pix[4*i+2], rgba.Pix[4*i+3] = px[j], px[j+1], px[j+2], 255
			}
			img = rgba
		}
	default:
		return sd, false
	}

	nw, nh := *w, *h
	if m := max(nw, nh); m > lv.maxDim {
		nw, nh = max(1, nw*lv.maxDim/m), max(1, nh*lv.maxDim/m)
	}
	// Un JPEG déjà petit et à la bonne taille : le réencoder l'abîmerait pour rien.
	if wasJPEG && nw == *w && len(sd.Raw) < *w**h/6 {
		return sd, false
	}
	if nw != *w || nh != *h {
		img = shrinkImage(img, nw, nh, comps == 1)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: lv.quality}); err != nil {
		return sd, false
	}
	oldLen := len(sd.Raw)
	if oldLen == 0 && sd.StreamLength != nil {
		oldLen = int(*sd.StreamLength)
	}
	if oldLen == 0 || buf.Len() > oldLen*85/100 { // gain trop faible : on garde l'original
		return sd, false
	}

	nd := types.Dict{}
	for k, v := range d {
		nd[k] = v
	}
	nd.Delete("DecodeParms")
	nd.Delete("Filter")
	nd.Update("Width", types.Integer(nw))
	nd.Update("Height", types.Integer(nh))
	nd.Update("BitsPerComponent", types.Integer(8))
	nd.InsertName("Filter", filter.DCT)
	l := int64(buf.Len())
	nd.Update("Length", types.Integer(l))
	return types.StreamDict{
		Dict:           nd,
		StreamLength:   &l,
		FilterPipeline: []types.PDFFilter{{Name: filter.DCT}},
		Raw:            buf.Bytes(),
	}, true
}

// pdfColorComps : 1 (gris) ou 3 (RVB) pour les espaces de couleur simples,
// 0 pour tout le reste (indexé, CMJN, Lab, tons directs…).
func pdfColorComps(ctx *model.Context, d types.Dict) int {
	o, found := d.Find("ColorSpace")
	if !found {
		return 0
	}
	o, err := ctx.Dereference(o)
	if err != nil || o == nil {
		return 0
	}
	switch cs := o.(type) {
	case types.Name:
		switch cs.Value() {
		case "DeviceGray", "CalGray", "G":
			return 1
		case "DeviceRGB", "CalRGB", "RGB":
			return 3
		}
	case types.Array:
		if len(cs) < 2 {
			return 0
		}
		name, _ := cs[0].(types.Name)
		switch name.Value() {
		case "CalGray":
			return 1
		case "CalRGB":
			return 3
		case "ICCBased":
			sd, _, err := ctx.DereferenceStreamDict(cs[1])
			if err != nil || sd == nil {
				return 0
			}
			if n := sd.IntEntry("N"); n != nil && (*n == 1 || *n == 3) {
				return *n
			}
		}
	}
	return 0
}

// shrinkImage réduit une image par moyenne des pixels couverts (net et sans
// moirage pour une réduction, ce qui convient aux scans).
func shrinkImage(src image.Image, nw, nh int, gray bool) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	at := func(x, y int) (r, g, bl uint32) {
		switch im := src.(type) {
		case *image.Gray:
			v := uint32(im.Pix[y*im.Stride+x])
			return v, v, v
		case *image.RGBA:
			i := y*im.Stride + 4*x
			return uint32(im.Pix[i]), uint32(im.Pix[i+1]), uint32(im.Pix[i+2])
		case *image.YCbCr:
			yy := im.Y[im.YOffset(x+b.Min.X, y+b.Min.Y)]
			ci := im.COffset(x+b.Min.X, y+b.Min.Y)
			r8, g8, b8 := color.YCbCrToRGB(yy, im.Cb[ci], im.Cr[ci])
			return uint32(r8), uint32(g8), uint32(b8)
		}
		r, g, bl, _ = src.At(x+b.Min.X, y+b.Min.Y).RGBA()
		return r >> 8, g >> 8, bl >> 8
	}
	var outG *image.Gray
	var outC *image.RGBA
	if gray {
		outG = image.NewGray(image.Rect(0, 0, nw, nh))
	} else {
		outC = image.NewRGBA(image.Rect(0, 0, nw, nh))
	}
	for y := 0; y < nh; y++ {
		y0, y1 := y*sh/nh, max((y+1)*sh/nh, y*sh/nh+1)
		for x := 0; x < nw; x++ {
			x0, x1 := x*sw/nw, max((x+1)*sw/nw, x*sw/nw+1)
			var r, g, bl, n uint32
			for yy := y0; yy < y1 && yy < sh; yy++ {
				for xx := x0; xx < x1 && xx < sw; xx++ {
					pr, pg, pb := at(xx, yy)
					r, g, bl, n = r+pr, g+pg, bl+pb, n+1
				}
			}
			if n == 0 {
				n = 1
			}
			if gray {
				outG.Pix[y*outG.Stride+x] = uint8(r / n)
			} else {
				i := y*outC.Stride + 4*x
				outC.Pix[i], outC.Pix[i+1], outC.Pix[i+2], outC.Pix[i+3] = uint8(r/n), uint8(g/n), uint8(bl/n), 255
			}
		}
	}
	if gray {
		return outG
	}
	return outC
}
