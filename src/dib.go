package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"

	_ "golang.org/x/image/webp"
)

// dibToPNG convertit une image du presse-papier Windows (format CF_DIB :
// en-tête BITMAPINFOHEADER suivi des pixels) en PNG.
func dibToPNG(b []byte) ([]byte, error) {
	if len(b) < 40 {
		return nil, errors.New("image du presse-papier illisible")
	}
	le := binary.LittleEndian
	hdr := int(le.Uint32(b[0:]))
	w := int(int32(le.Uint32(b[4:])))
	h := int(int32(le.Uint32(b[8:])))
	bpp := int(le.Uint16(b[14:]))
	comp := le.Uint32(b[16:])
	clrUsed := int(le.Uint32(b[32:]))
	if hdr < 40 || hdr > len(b) || w <= 0 || h == 0 || w > 30000 {
		return nil, errors.New("en-tête d'image inattendu")
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	if bpp != 24 && bpp != 32 {
		return nil, errors.New("format d'image du presse-papier non pris en charge")
	}
	if comp != 0 && comp != 3 { // BI_RGB, BI_BITFIELDS
		return nil, errors.New("image compressée non prise en charge")
	}
	off := hdr
	if comp == 3 && hdr == 40 {
		off += 12 // trois masques après l'en-tête
	}
	off += clrUsed * 4
	stride := ((w*bpp + 31) / 32) * 4
	if off+stride*h > len(b) {
		return nil, errors.New("image du presse-papier tronquée")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Beaucoup d'applis laissent l'alpha à zéro : dans ce cas on l'ignore.
	alphaUsed := false
	if bpp == 32 {
		for y := 0; y < h && !alphaUsed; y++ {
			row := b[off+y*stride:]
			for x := 0; x < w; x++ {
				if row[x*4+3] != 0 {
					alphaUsed = true
					break
				}
			}
		}
	}
	for y := 0; y < h; y++ {
		sy := y
		if !topDown {
			sy = h - 1 - y
		}
		row := b[off+sy*stride:]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			if bpp == 24 {
				c = color.NRGBA{row[x*3+2], row[x*3+1], row[x*3], 255}
			} else {
				a := uint8(255)
				if alphaUsed {
					a = row[x*4+3]
				}
				c = color.NRGBA{row[x*4+2], row[x*4+1], row[x*4], a}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// bgraToPNG encode des pixels BGRA de haut en bas (capture d'écran GDI).
func bgraToPNG(px []byte, w, h int) ([]byte, error) {
	if len(px) < w*h*4 {
		return nil, errors.New("capture incomplète")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.Pix[i*4+0] = px[i*4+2]
		img.Pix[i*4+1] = px[i*4+1]
		img.Pix[i*4+2] = px[i*4+0]
		img.Pix[i*4+3] = 255
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const maxImagePixels = 150_000_000

// decodeImage lit un PNG, JPEG, GIF ou WebP.
func decodeImage(b []byte) (image.Image, string, error) {
	// Taille vérifiée avant de décoder : une image piégée de 30 000 × 30 000
	// demanderait plusieurs Go de mémoire.
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, "", fmt.Errorf("image trop grande (%d × %d pixels)", cfg.Width, cfg.Height)
	}
	img, format, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		if len(b) > 12 && string(b[4:8]) == "ftyp" {
			return nil, "", errors.New("format HEIC non pris en charge : sur l'iPhone, ajouter l'action « Convertir l'image » (JPEG) avant l'envoi")
		}
		for _, sig := range []string{"\x89PNG", "\xff\xd8\xff", "GIF8", "RIFF"} {
			if bytes.HasPrefix(b, []byte(sig)) { // bon format, contenu coupé ou vide
				return nil, "", errors.New("image abîmée ou incomplète : elle ne s'ouvre pas")
			}
		}
		return nil, "", errors.New("image illisible (formats acceptés : PNG, JPEG, GIF, WebP)")
	}
	return img, format, nil
}

// toPNG convertit une image PNG/JPEG/GIF en PNG.
func toPNG(b []byte) ([]byte, error) {
	if len(b) > 8 && string(b[1:4]) == "PNG" {
		if _, _, err := decodeImage(b); err != nil {
			return nil, err
		}
		return b, nil
	}
	img, _, err := decodeImage(b)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// imageToDIB produit un CF_DIB 32 bits (de bas en haut), transparence
// aplatie sur fond blanc pour les applis qui ignorent l'alpha.
func imageToDIB(img image.Image) []byte {
	r := img.Bounds()
	w, h := r.Dx(), r.Dy()
	stride := w * 4
	out := make([]byte, 40+stride*h)
	le := binary.LittleEndian
	le.PutUint32(out[0:], 40)
	le.PutUint32(out[4:], uint32(w))
	le.PutUint32(out[8:], uint32(h))
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], 32)
	le.PutUint32(out[20:], uint32(stride*h))
	for y := 0; y < h; y++ {
		row := out[40+(h-1-y)*stride:]
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(r.Min.X+x, r.Min.Y+y)).(color.NRGBA)
			a := uint32(c.A)
			blend := func(v uint8) byte { return byte((uint32(v)*a + 255*(255-a)) / 255) }
			row[x*4+0] = blend(c.B)
			row[x*4+1] = blend(c.G)
			row[x*4+2] = blend(c.R)
			row[x*4+3] = 255
		}
	}
	return out
}
