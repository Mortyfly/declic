package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Fichiers

func pathList(s string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if p := cleanPath(l); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	_ = out.Sync() // l'original est parfois supprimé juste après
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	_ = os.Chtimes(dst, time.Now(), st.ModTime())
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

// copyOrMove copie ou déplace sans jamais écraser : un nom libre est choisi.
func copyOrMove(paths []string, destDir string, move bool) ([]string, error) {
	if destDir == "" {
		return nil, errors.New("aucun dossier de destination")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			return out, fmt.Errorf("introuvable : %s", p)
		}
		dst := uniquePath(destDir, filepath.Base(p))
		if move {
			if err := os.Rename(p, dst); err == nil {
				out = append(out, dst)
				continue
			}
			// autre disque : copie puis suppression de l'original
		}
		if st.IsDir() {
			err = copyTree(p, dst)
		} else {
			err = copyFile(p, dst)
		}
		if err != nil {
			return out, err
		}
		if move {
			if err := os.RemoveAll(p); err != nil {
				return out, fmt.Errorf("copié mais l'original n'a pas pu être retiré : %v", err)
			}
		}
		out = append(out, dst)
	}
	return out, nil
}

func renameFile(p, newName string, keepExt bool) (string, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return "", errors.New("nouveau nom vide")
	}
	if keepExt && filepath.Ext(newName) == "" {
		newName += filepath.Ext(p)
	}
	// une date « 10/10/2026 » dans un nom devient « 10-10-2026 »
	clean := sanitizeFilename(strings.NewReplacer("/", "-", "\\", "-", ":", "h").Replace(newName))
	if clean == filepath.Base(p) {
		return p, nil
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("introuvable : %s", p)
	}
	dst := uniquePath(filepath.Dir(p), clean)
	return dst, os.Rename(p, dst)
}

func listFolder(dir, pattern string, recursive bool, sortBy string, limit int) ([]string, error) {
	if dir == "" {
		return nil, errors.New("aucun dossier indiqué")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("dossier introuvable : %s", dir)
	}
	pats := strings.FieldsFunc(pattern, func(r rune) bool { return r == ';' || r == ',' || r == ' ' })
	match := func(name string) bool {
		if len(pats) == 0 {
			return true
		}
		for _, p := range pats {
			if ok, _ := filepath.Match(strings.ToLower(p), strings.ToLower(name)); ok {
				return true
			}
		}
		return false
	}
	type entry struct {
		path string
		mod  time.Time
	}
	var found []entry
	walk := func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // dossier inaccessible : on continue
		}
		if p == dir {
			return nil
		}
		if d.IsDir() {
			if !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if match(d.Name()) {
			info, err := d.Info()
			if err == nil {
				found = append(found, entry{p, info.ModTime()})
			}
		}
		if len(found) > 20000 {
			return errors.New("trop de fichiers")
		}
		return nil
	}
	if err := filepath.WalkDir(dir, walk); err != nil && len(found) == 0 {
		return nil, err
	}
	switch sortBy {
	case "newest":
		sort.Slice(found, func(i, j int) bool { return found[i].mod.After(found[j].mod) })
	case "oldest":
		sort.Slice(found, func(i, j int) bool { return found[i].mod.Before(found[j].mod) })
	default:
		sort.Slice(found, func(i, j int) bool { return strings.ToLower(found[i].path) < strings.ToLower(found[j].path) })
	}
	if limit > 0 && len(found) > limit {
		found = found[:limit]
	}
	out := make([]string, len(found))
	for i, e := range found {
		out[i] = e.path
	}
	return out, nil
}

func fileInfo(p, what string) (string, error) {
	st, err := os.Stat(p)
	if err != nil && what != "name" && what != "name_noext" && what != "ext" && what != "folder" {
		return "", fmt.Errorf("introuvable : %s", p)
	}
	base := filepath.Base(p)
	switch what {
	case "name":
		return base, nil
	case "name_noext":
		return strings.TrimSuffix(base, filepath.Ext(base)), nil
	case "ext":
		return strings.TrimPrefix(strings.ToLower(filepath.Ext(base)), "."), nil
	case "folder":
		return filepath.Dir(p), nil
	case "size":
		return humanSize(st.Size()), nil
	case "bytes":
		return fmt.Sprint(st.Size()), nil
	case "modified":
		return formatDate(st.ModTime(), "jj/mm/aaaa hh:mn"), nil
	}
	return "", fmt.Errorf("information inconnue « %s »", what)
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d o", n)
	case n < 1<<20:
		return formatNumber(float64(n)/1024, 0, true) + " Ko"
	case n < 1<<30:
		return formatNumber(float64(n)/(1<<20), 1, true) + " Mo"
	}
	return formatNumber(float64(n)/(1<<30), 2, true) + " Go"
}

// ---------------------------------------------------------------------------
// Archives zip

func zipPaths(paths []string, dest string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("rien à compresser")
	}
	if dest == "" {
		base := strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
		if len(paths) > 1 {
			base = "Archive " + time.Now().Format("2006-01-02 15-04")
		}
		dest = uniquePath(filepath.Dir(paths[0]), base+".zip")
	} else if !strings.EqualFold(filepath.Ext(dest), ".zip") {
		dest += ".zip"
	}
	if _, err := os.Stat(dest); err == nil {
		dest = uniquePath(filepath.Dir(dest), filepath.Base(dest))
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	addFile := func(src, name string, info fs.FileInfo) error {
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(name)
		h.Method = zip.Deflate
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	}
	var werr error
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			werr = fmt.Errorf("introuvable : %s", p)
			break
		}
		if !st.IsDir() {
			if werr = addFile(p, filepath.Base(p), st); werr != nil {
				break
			}
			continue
		}
		root := filepath.Dir(p)
		werr = filepath.Walk(p, func(q string, info fs.FileInfo, err error) error {
			if err != nil || info.IsDir() || q == dest {
				return err
			}
			rel, _ := filepath.Rel(root, q)
			return addFile(q, rel, info)
		})
		if werr != nil {
			break
		}
	}
	if err := zw.Close(); werr == nil {
		werr = err
	}
	if err := f.Close(); werr == nil {
		werr = err
	}
	if werr != nil {
		os.Remove(dest)
		return "", werr
	}
	return dest, nil
}

func unzipTo(src, dest string) (string, error) {
	r, err := zip.OpenReader(src)
	if err != nil {
		return "", fmt.Errorf("archive illisible : %v", err)
	}
	defer r.Close()
	if dest == "" {
		dest = uniquePath(filepath.Dir(src), strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	for _, f := range r.File {
		target := filepath.Join(dest, filepath.FromSlash(f.Name))
		abs, _ := filepath.Abs(target)
		if abs != absDest && !strings.HasPrefix(abs, absDest+string(os.PathSeparator)) {
			return "", fmt.Errorf("archive dangereuse ignorée (chemin « %s »)", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if _, err := os.Stat(target); err == nil {
			target = uniquePath(filepath.Dir(target), filepath.Base(target))
		}
		in, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.Create(target)
		if err != nil {
			in.Close()
			return "", err
		}
		_, err = io.Copy(out, io.LimitReader(in, 8<<30))
		in.Close()
		out.Close()
		if err != nil {
			return "", err
		}
	}
	return dest, nil
}

// ---------------------------------------------------------------------------
// Images

func loadImage(p string) (image.Image, string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, "", fmt.Errorf("image introuvable : %s", p)
	}
	img, format, err := decodeImage(b)
	if err != nil {
		return nil, "", err
	}
	if format == "jpeg" {
		img = applyOrientation(img, exifOrientation(b))
	}
	return img, format, nil
}

func saveImage(img image.Image, p, format string, quality int) error {
	var buf bytes.Buffer
	switch format {
	case "jpeg", "jpg":
		if quality <= 0 || quality > 100 {
			quality = 88
		}
		if err := jpeg.Encode(&buf, flatten(img), &jpeg.Options{Quality: quality}); err != nil {
			return err
		}
	default:
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
	}
	return os.WriteFile(p, buf.Bytes(), 0o644)
}

// flatten pose l'image sur un fond blanc (le JPEG n'a pas de transparence).
func flatten(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			a := uint32(c.A)
			bl := func(v uint8) uint8 { return uint8((uint32(v)*a + 255*(255-a)) / 255) }
			out.SetRGBA(x, y, color.RGBA{bl(c.R), bl(c.G), bl(c.B), 255})
		}
	}
	return out
}

// resizeImage réduit (jamais n'agrandit) en gardant les proportions,
// avec un filtre par moyenne de zone (net et sans crénelage).
func resizeImage(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := 1.0
	if maxW > 0 && w > maxW {
		scale = float64(maxW) / float64(w)
	}
	if maxH > 0 && float64(h)*scale > float64(maxH) {
		scale = float64(maxH) / float64(h)
	}
	if scale >= 1 {
		return src
	}
	nw, nh := int(float64(w)*scale+0.5), int(float64(h)*scale+0.5)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	in := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			in.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for oy := 0; oy < nh; oy++ {
		y0, y1 := oy*h/nh, (oy+1)*h/nh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for ox := 0; ox < nw; ox++ {
			x0, x1 := ox*w/nw, (ox+1)*w/nw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bb, a, n uint64
			for y := y0; y < y1; y++ {
				i := in.PixOffset(x0, y)
				for x := x0; x < x1; x++ {
					pa := uint64(in.Pix[i+3])
					r += uint64(in.Pix[i]) * pa
					g += uint64(in.Pix[i+1]) * pa
					bb += uint64(in.Pix[i+2]) * pa
					a += pa
					n++
					i += 4
				}
			}
			j := out.PixOffset(ox, oy)
			if a > 0 {
				out.Pix[j], out.Pix[j+1], out.Pix[j+2] = uint8(r/a), uint8(g/a), uint8(bb/a)
			}
			out.Pix[j+3] = uint8(a / n)
		}
	}
	return out
}

func rotateImage(src image.Image, deg int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var out *image.NRGBA
	switch ((deg % 360) + 360) % 360 {
	case 90:
		out = image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case 180:
		out = image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	case 270:
		out = image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				out.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
	default:
		return src
	}
	return out
}

func mirrorImage(src image.Image) image.Image {
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(b.Dx()-1-x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// applyOrientation redresse les photos selon l'indication EXIF (iPhone).
func applyOrientation(img image.Image, o int) image.Image {
	switch o {
	case 2:
		return mirrorImage(img)
	case 3:
		return rotateImage(img, 180)
	case 4:
		return mirrorImage(rotateImage(img, 180))
	case 5:
		return mirrorImage(rotateImage(img, 90))
	case 6:
		return rotateImage(img, 90)
	case 7:
		return mirrorImage(rotateImage(img, 270))
	case 8:
		return rotateImage(img, 270)
	}
	return img
}

// exifOrientation lit la balise 0x0112 d'un JPEG (1 si absente).
func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 < len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xE1 && i+4+size <= len(b) && size > 14 && string(b[i+4:i+10]) == "Exif\x00\x00" {
			t := b[i+10 : i+2+size]
			if len(t) < 8 {
				return 1
			}
			var bo binary.ByteOrder
			switch string(t[:2]) {
			case "II":
				bo = binary.LittleEndian
			case "MM":
				bo = binary.BigEndian
			default:
				return 1
			}
			off := int(bo.Uint32(t[4:]))
			if off+2 > len(t) {
				return 1
			}
			n := int(bo.Uint16(t[off:]))
			for k := 0; k < n; k++ {
				e := off + 2 + k*12
				if e+12 > len(t) {
					return 1
				}
				if bo.Uint16(t[e:]) == 0x0112 {
					v := int(bo.Uint16(t[e+8:]))
					if v >= 1 && v <= 8 {
						return v
					}
					return 1
				}
			}
			return 1
		}
		if marker == 0xDA {
			return 1
		}
		i += 2 + size
	}
	return 1
}

// derivedPath : « photo.jpg » → « photo (réduite).jpg » dans le même dossier.
func derivedPath(p, suffix, ext string) string {
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	if ext == "" {
		ext = filepath.Ext(p)
	}
	return uniquePath(filepath.Dir(p), base+" ("+suffix+")"+ext)
}
