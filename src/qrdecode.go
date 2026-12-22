package main

import (
	"errors"
	"image"
	"math"
	"math/bits"
	"sort"
	"strings"
	"unicode/utf8"
)

// Lecture des QR codes d'une image (capture d'écran, photo), sans dépendance.
// Repérage des trois carrés d'angle, grille redressée, correction d'erreurs
// Reed-Solomon, puis décodage du texte.

var errNoQR = errors.New("aucun QR code lisible dans l'image")

type qrBitmap struct {
	w, h int
	dark []bool
}

func (b *qrBitmap) at(x, y int) bool {
	return x >= 0 && y >= 0 && x < b.w && y < b.h && b.dark[y*b.w+x]
}

// decodeQR renvoie le texte de chaque QR code trouvé, de haut en bas.
func decodeQR(img image.Image) ([]string, error) {
	gray, w, h := grayPixels(img)
	type hit struct {
		text string
		y, x float64
	}
	var hits []hit
	seen := map[string]bool{}
	for _, bm := range binarizations(gray, w, h) {
		for _, f := range locateQR(bm) {
			text, err := f.read(bm)
			if err != nil || seen[text] {
				continue
			}
			seen[text] = true
			hits = append(hits, hit{text, f.tl.y, f.tl.x})
		}
		if len(hits) > 0 {
			break
		}
	}
	if len(hits) == 0 {
		return nil, errNoQR
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].y < hits[j].y })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.text
	}
	return out, nil
}

func grayPixels(img image.Image) ([]uint8, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			white := 0xffff - a // transparent sur fond blanc
			out[y*w+x] = uint8(((r+white)*299 + (g+white)*587 + (bl+white)*114) / 1000 >> 8)
		}
	}
	return out, w, h
}

// binarizations : l'image en noir et blanc, de plusieurs façons (seuil global,
// seuil local pour un éclairage inégal, puis couleurs inversées).
func binarizations(g []uint8, w, h int) []*qrBitmap {
	var hist [256]int
	for _, v := range g {
		hist[v]++
	}
	otsu := otsuLevel(hist, len(g))
	global := func(t int, inv bool) *qrBitmap {
		b := &qrBitmap{w, h, make([]bool, len(g))}
		for i, v := range g {
			b.dark[i] = (int(v) < t) != inv
		}
		return b
	}
	local := func(win int, inv bool) *qrBitmap {
		sum := make([]int64, (w+1)*(h+1))
		for y := 0; y < h; y++ {
			var row int64
			for x := 0; x < w; x++ {
				row += int64(g[y*w+x])
				sum[(y+1)*(w+1)+x+1] = sum[y*(w+1)+x+1] + row
			}
		}
		b := &qrBitmap{w, h, make([]bool, len(g))}
		for y := 0; y < h; y++ {
			y0, y1 := max(0, y-win), min(h, y+win+1)
			for x := 0; x < w; x++ {
				x0, x1 := max(0, x-win), min(w, x+win+1)
				s := sum[y1*(w+1)+x1] - sum[y0*(w+1)+x1] - sum[y1*(w+1)+x0] + sum[y0*(w+1)+x0]
				mean := s / int64((x1-x0)*(y1-y0))
				b.dark[y*w+x] = (int64(g[y*w+x]) < mean-4) != inv
			}
		}
		return b
	}
	win := max(12, min(w, h)/12)
	return []*qrBitmap{global(128, false), global(otsu, false), local(win, false), local(40, false), global(128, true), local(win, true)}
}

func otsuLevel(hist [256]int, n int) int {
	total := 0.0
	for i, c := range hist {
		total += float64(i * c)
	}
	var wb, sb, best float64
	level := 128
	for i, c := range hist {
		wb += float64(c)
		wf := float64(n) - wb
		if wb == 0 || wf == 0 {
			continue
		}
		sb += float64(i * c)
		d := sb/wb - (total-sb)/wf
		if v := wb * wf * d * d; v > best {
			best, level = v, i+1
		}
	}
	return level
}

// ------------------------------------------------------------ repérage

type qrPoint struct{ x, y float64 }

func qrDist(a, b qrPoint) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

type qrFinder struct {
	qrPoint
	size float64 // taille d'un module
	n    int
}

type qrFound struct {
	tl, tr, bl qrPoint
	module     float64
	dim        int
}

// ratioOK : cinq bandes 1:1:3:1:1.
func ratioOK(c [5]int) (float64, bool) {
	total := c[0] + c[1] + c[2] + c[3] + c[4]
	if total < 7 {
		return 0, false
	}
	m := float64(total) / 7
	tol := m * 0.6
	for i, want := range [5]float64{1, 1, 3, 1, 1} {
		if c[i] == 0 || math.Abs(float64(c[i])-want*m) > tol*math.Max(1, want*0.7) {
			return 0, false
		}
	}
	return m, true
}

// cross vérifie les bandes à travers (x, y) dans une direction ; renvoie le centre.
func (b *qrBitmap) cross(x, y, dx, dy int) (float64, float64, bool) {
	if !b.at(x, y) {
		return 0, 0, false
	}
	limit := b.w + b.h
	var c [5]int
	walk := func(s int) int { // dans le sens s : 2 (noir), puis blanc, puis noir
		i := 0
		for i < limit && b.at(x+s*dx*(i+1), y+s*dy*(i+1)) {
			i++
		}
		half := i
		j := i
		inside := func(k int) bool {
			px, py := x+s*dx*(k+1), y+s*dy*(k+1)
			return px >= 0 && py >= 0 && px < b.w && py < b.h
		}
		for inside(j) && !b.at(x+s*dx*(j+1), y+s*dy*(j+1)) {
			j++
		}
		k := j
		for inside(k) && b.at(x+s*dx*(k+1), y+s*dy*(k+1)) {
			k++
		}
		if s < 0 {
			c[1], c[0] = j-i, k-j
		} else {
			c[3], c[4] = j-i, k-j
		}
		return half
	}
	left, right := walk(-1), walk(1)
	c[2] = left + right + 1
	m, ok := ratioOK(c)
	return float64(right-left) / 2, m, ok
}

func locateQR(b *qrBitmap) []qrFound {
	var fs []*qrFinder
	add := func(p qrPoint, m float64) {
		for _, f := range fs {
			if qrDist(f.qrPoint, p) < f.size*3 && math.Abs(f.size-m) < math.Max(1, f.size*0.5) {
				n := float64(f.n)
				f.x, f.y, f.size = (f.x*n+p.x)/(n+1), (f.y*n+p.y)/(n+1), (f.size*n+m)/(n+1)
				f.n++
				return
			}
		}
		if len(fs) < 400 {
			fs = append(fs, &qrFinder{p, m, 1})
		}
	}
	for y := 0; y < b.h; y++ {
		var runs [5]int
		n := 0 // bandes vues, la dernière en cours
		cur := false
		flush := func(end int) {
			if n < 5 || !cur {
				return
			}
			if _, ok := ratioOK(runs); !ok {
				return
			}
			cx := end - runs[4] - runs[3] - (runs[2]+1)/2
			dy, mv, ok := b.cross(cx, y, 0, 1)
			if !ok {
				return
			}
			cy := y + int(math.Round(dy))
			dx, mh, ok := b.cross(cx, cy, 1, 0)
			if !ok || math.Abs(mv-mh) > 0.5*math.Max(mv, mh) {
				return
			}
			add(qrPoint{float64(cx) + dx + 0.5, float64(y) + dy + 0.5}, (mv+mh)/2)
		}
		for x := 0; x <= b.w; x++ {
			d := x < b.w && b.at(x, y)
			if x < b.w && d == cur && n > 0 {
				runs[4]++
				continue
			}
			if x == b.w || d != cur || n == 0 {
				flush(x)
				if x == b.w {
					break
				}
				copy(runs[:], runs[1:])
				runs[4] = 1
				cur = d
				n++
			}
		}
	}
	// Les repères vus sur plusieurs lignes d'abord : 24 au plus, pour rester rapide.
	good := fs[:0]
	for _, f := range fs {
		if f.n >= 2 || f.size < 1.6 {
			good = append(good, f)
		}
	}
	sort.SliceStable(good, func(i, j int) bool { return float64(good[i].n)/good[i].size > float64(good[j].n)/good[j].size })
	if len(good) > 24 {
		good = good[:24]
	}
	type cand struct {
		f     qrFound
		score float64
	}
	var cands []cand
	for i, a := range good { // a : le coin de l'angle droit (haut gauche)
		for j, p := range good {
			for k := j + 1; k < len(good); k++ {
				q := good[k]
				if i == j || i == k {
					continue
				}
				m := (a.size + p.size + q.size) / 3
				if math.Max(a.size, math.Max(p.size, q.size)) > 1.45*math.Min(a.size, math.Min(p.size, q.size)) {
					continue
				}
				d1, d2, hyp := qrDist(a.qrPoint, p.qrPoint), qrDist(a.qrPoint, q.qrPoint), qrDist(p.qrPoint, q.qrPoint)
				if math.Abs(d1-d2) > 0.2*math.Max(d1, d2) || math.Abs(hyp-math.Hypot(d1, d2)) > 0.12*hyp {
					continue
				}
				dim := (d1+d2)/2/m + 7
				if dim < 18 || dim > 185 {
					continue
				}
				tr, bl := p.qrPoint, q.qrPoint
				if (tr.x-a.x)*(bl.y-a.y)-(tr.y-a.y)*(bl.x-a.x) < 0 {
					tr, bl = bl, tr
				}
				cands = append(cands, cand{qrFound{a.qrPoint, tr, bl, m, int(math.Round((dim-17)/4))*4 + 17},
					math.Abs(d1-d2)/d1 + math.Abs(hyp-math.Hypot(d1, d2))/hyp})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score < cands[j].score })
	if len(cands) > 40 {
		cands = cands[:40]
	}
	out := make([]qrFound, len(cands))
	for i, c := range cands {
		out[i] = c.f
	}
	return out
}

// ------------------------------------------------------------ lecture de la grille

// quadMap : transformation projective du carré (u, v) vers l'image.
type quadMap [9]float64

func (m quadMap) at(u, v float64) (float64, float64) {
	d := m[6]*u + m[7]*v + m[8]
	return (m[0]*u + m[1]*v + m[2]) / d, (m[3]*u + m[4]*v + m[5]) / d
}

// solveQuad trouve la transformation qui envoie src[i] sur dst[i] (4 points).
func solveQuad(src, dst [4]qrPoint) (quadMap, bool) {
	var a [8][9]float64
	for i := 0; i < 4; i++ {
		u, v, x, y := src[i].x, src[i].y, dst[i].x, dst[i].y
		a[2*i] = [9]float64{u, v, 1, 0, 0, 0, -u * x, -v * x, x}
		a[2*i+1] = [9]float64{0, 0, 0, u, v, 1, -u * y, -v * y, y}
	}
	for c := 0; c < 8; c++ {
		p := c
		for r := c + 1; r < 8; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-9 {
			return quadMap{}, false
		}
		a[c], a[p] = a[p], a[c]
		for r := 0; r < 8; r++ {
			if r == c {
				continue
			}
			f := a[r][c] / a[c][c]
			for k := c; k < 9; k++ {
				a[r][k] -= f * a[c][k]
			}
		}
	}
	var m quadMap
	for i := 0; i < 8; i++ {
		m[i] = a[i][8] / a[i][i]
	}
	m[8] = 1
	return m, true
}

func (f qrFound) read(b *qrBitmap) (string, error) {
	// La taille estimée peut être fausse d'un cran : les voisines sont essayées.
	for _, dim := range []int{f.dim, f.dim - 4, f.dim + 4} {
		if dim < 21 || dim > 177 {
			continue
		}
		d := float64(dim)
		br := qrPoint{f.tr.x + f.bl.x - f.tl.x, f.tr.y + f.bl.y - f.tl.y}
		src := [4]qrPoint{{3.5, 3.5}, {d - 3.5, 3.5}, {3.5, d - 3.5}, {d - 3.5, d - 3.5}}
		var maps []quadMap
		if dim > 21 {
			// Petit carré d'alignement en bas à droite : il corrige la perspective.
			t := (d - 6.5 - 3.5) / (d - 7)
			guess := qrPoint{f.tl.x + t*(br.x-f.tl.x), f.tl.y + t*(br.y-f.tl.y)}
			if p, ok := b.findAlignment(guess, f.module); ok {
				if m, ok := solveQuad([4]qrPoint{src[0], src[1], src[2], {d - 6.5, d - 6.5}}, [4]qrPoint{f.tl, f.tr, f.bl, p}); ok {
					maps = append(maps, m)
				}
			}
		}
		if m, ok := solveQuad(src, [4]qrPoint{f.tl, f.tr, f.bl, br}); ok {
			maps = append(maps, m)
		}
		for _, m := range maps {
			grid := make([]bool, dim*dim)
			for y := 0; y < dim; y++ {
				for x := 0; x < dim; x++ {
					px, py := m.at(float64(x)+0.5, float64(y)+0.5)
					grid[y*dim+x] = b.at(int(math.Floor(px)), int(math.Floor(py)))
				}
			}
			if s, err := decodeQRGrid(grid, dim); err == nil {
				return s, nil
			}
		}
	}
	return "", errNoQR
}

// findAlignment cherche le motif 1:1:1 (blanc, noir, blanc autour du centre).
func (b *qrBitmap) findAlignment(g qrPoint, m float64) (qrPoint, bool) {
	r := int(math.Max(4, m*6))
	best, found, bestD := qrPoint{}, false, math.MaxFloat64
	for y := int(g.y) - r; y <= int(g.y)+r; y++ {
		for x := int(g.x) - r; x <= int(g.x)+r; x++ {
			if !b.at(x, y) {
				continue
			}
			ok := true
			for i := 0; i < 8 && ok; i++ {
				a := float64(i) * math.Pi / 4
				k := 1.0
				if i%2 == 1 {
					k = math.Sqrt2
				}
				dx, dy := math.Cos(a)*k*m, math.Sin(a)*k*m
				ok = !b.at(int(math.Floor(float64(x)+0.5+dx)), int(math.Floor(float64(y)+0.5+dy))) &&
					b.at(int(math.Floor(float64(x)+0.5+2*dx)), int(math.Floor(float64(y)+0.5+2*dy)))
			}
			if !ok {
				continue
			}
			// Centre du carré noir du milieu.
			x0, x1, y0, y1 := x, x, y, y
			for b.at(x0-1, y) && x-x0 < int(2*m)+2 {
				x0--
			}
			for b.at(x1+1, y) && x1-x < int(2*m)+2 {
				x1++
			}
			for b.at(x, y0-1) && y-y0 < int(2*m)+2 {
				y0--
			}
			for b.at(x, y1+1) && y1-y < int(2*m)+2 {
				y1++
			}
			p := qrPoint{float64(x0+x1+1) / 2, float64(y0+y1+1) / 2}
			if d := qrDist(p, g); d < bestD {
				best, bestD, found = p, d, true
			}
		}
	}
	return best, found
}

// ------------------------------------------------------------ décodage

var qrECWords = [4][40]int{ // L, M, Q, H : mots de correction par bloc
	{7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	{10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28},
	{13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
	{17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30},
}

var qrBlocks = [4][40]int{ // nombre de blocs
	{1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25},
	{1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49},
	{1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68},
	{1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81},
}

// qrAlign : positions des carrés d'alignement d'une version.
func qrAlign(version int) []int {
	if version == 1 {
		return nil
	}
	n := version/7 + 2
	step := 26
	if version != 32 {
		step = (version*4 + n*2 + 1) / (n*2 - 2) * 2
	}
	out := make([]int, n)
	out[0] = 6
	for i, p := n-1, version*4+10; i > 0; i, p = i-1, p-step {
		out[i] = p
	}
	return out
}

// qrFunction : les modules qui ne portent pas de données.
func qrFunction(dim int) []bool {
	f := make([]bool, dim*dim)
	fill := func(x, y, w, h int) {
		for j := max(0, y); j < min(dim, y+h); j++ {
			for i := max(0, x); i < min(dim, x+w); i++ {
				f[j*dim+i] = true
			}
		}
	}
	fill(0, 0, 9, 9)
	fill(dim-8, 0, 8, 9)
	fill(0, dim-8, 9, 8)
	fill(6, 0, 1, dim)
	fill(0, 6, dim, 1)
	version := (dim - 17) / 4
	pos := qrAlign(version)
	for i, y := range pos {
		for j, x := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue
			}
			fill(x-2, y-2, 5, 5)
		}
	}
	if version >= 7 {
		fill(dim-11, 0, 3, 6)
		fill(0, dim-11, 6, 3)
	}
	return f
}

func qrFormat(g []bool, dim int) (level, mask int, ok bool) {
	bit := func(x, y int) int {
		if g[y*dim+x] {
			return 1
		}
		return 0
	}
	a, b := 0, 0
	for i := 0; i < 15; i++ { // du bit 0 au bit 14
		var x, y int
		switch {
		case i < 6:
			x, y = 8, i
		case i == 6:
			x, y = 8, 7
		case i == 7:
			x, y = 8, 8
		case i == 8:
			x, y = 7, 8
		default:
			x, y = 14-i, 8
		}
		a |= bit(x, y) << i
		if i < 8 {
			b |= bit(dim-1-i, 8) << i
		} else {
			b |= bit(8, dim-15+i) << i
		}
	}
	best := 99
	for d := 0; d < 32; d++ {
		r := d
		for i := 0; i < 10; i++ {
			r = r<<1 ^ (r>>9)*0x537
		}
		code := (d<<10 | r) ^ 0x5412
		for _, v := range []int{a, b} {
			if n := bits.OnesCount(uint(v ^ code)); n < best {
				best, level, mask = n, d>>3, d&7
			}
		}
	}
	return []int{1, 0, 3, 2}[level], mask, best <= 3 // 00=M, 01=L, 10=H, 11=Q
}

func qrMasked(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	}
	return ((x+y)%2+x*y%3)%2 == 0
}

func decodeQRGrid(g []bool, dim int) (string, error) {
	level, mask, ok := qrFormat(g, dim)
	if !ok {
		return "", errNoQR
	}
	fn := qrFunction(dim)
	var words []byte
	cur, n := byte(0), 0
	for right := dim - 1; right > 0; right -= 2 {
		if right == 6 {
			right = 5
		}
		up := (right+1)&2 == 0
		for v := 0; v < dim; v++ {
			y := v
			if up {
				y = dim - 1 - v
			}
			for j := 0; j < 2; j++ {
				x := right - j
				if fn[y*dim+x] {
					continue
				}
				cur <<= 1
				if g[y*dim+x] != qrMasked(mask, x, y) {
					cur |= 1
				}
				if n++; n == 8 {
					words = append(words, cur)
					cur, n = 0, 0
				}
			}
		}
	}
	version := (dim - 17) / 4
	nb, ec := qrBlocks[level][version-1], qrECWords[level][version-1]
	short := len(words)/nb - ec
	longs := len(words) % nb
	blocks := make([][]byte, nb)
	i := 0
	for k := 0; k <= short; k++ { // données entrelacées
		for b := 0; b < nb; b++ {
			if k == short && b < nb-longs {
				continue
			}
			blocks[b] = append(blocks[b], words[i])
			i++
		}
	}
	for k := 0; k < ec; k++ {
		for b := 0; b < nb; b++ {
			blocks[b] = append(blocks[b], words[i])
			i++
		}
	}
	var data []byte
	for _, bl := range blocks {
		if !rsCorrect(bl, ec) {
			return "", errNoQR
		}
		data = append(data, bl[:len(bl)-ec]...)
	}
	return qrText(data, version)
}

// ------------------------------------------------------------ Reed-Solomon (GF 256, 0x11D)

var gfExp, gfLog = func() (e [512]byte, l [256]int) {
	x := 1
	for i := 0; i < 255; i++ {
		e[i], e[i+255] = byte(x), byte(x)
		l[x] = i
		if x <<= 1; x >= 256 {
			x ^= 0x11D
		}
	}
	return
}()

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[gfLog[a]+gfLog[b]]
}

func gfInv(a byte) byte { return gfExp[255-gfLog[a]] }

// rsCorrect répare le bloc sur place (Berlekamp-Massey, Chien, Forney).
func rsCorrect(b []byte, ec int) bool {
	synd := func() ([]byte, bool) {
		s, clean := make([]byte, ec), true
		for i := range s {
			var v byte
			for _, c := range b {
				v = gfMul(v, gfExp[i]) ^ c
			}
			s[i] = v
			clean = clean && v == 0
		}
		return s, clean
	}
	s, clean := synd()
	if clean {
		return true
	}
	sigma, prev := []byte{1}, []byte{1}
	l, m, bb := 0, 1, byte(1)
	for n := 0; n < ec; n++ {
		d := s[n]
		for i := 1; i <= l && i < len(sigma); i++ {
			d ^= gfMul(sigma[i], s[n-i])
		}
		if d == 0 {
			m++
			continue
		}
		c := gfMul(d, gfInv(bb))
		next := make([]byte, max(len(sigma), len(prev)+m))
		copy(next, sigma)
		for i, v := range prev {
			next[i+m] ^= gfMul(c, v)
		}
		if 2*l <= n {
			prev, bb, l, m = sigma, d, n+1-l, 1
		} else {
			m++
		}
		sigma = next
	}
	if 2*l > ec {
		return false
	}
	omega := make([]byte, ec)
	for i := range omega {
		for j := 0; j <= i && j < len(sigma); j++ {
			omega[i] ^= gfMul(sigma[j], s[i-j])
		}
	}
	found := 0
	for pos := range b {
		p := len(b) - 1 - pos
		xi := gfExp[(255-p%255)%255] // inverse de la position
		var v, d byte
		pw := byte(1)
		for i, c := range sigma {
			t := gfMul(c, pw)
			v ^= t
			if i%2 == 1 {
				d ^= t
			}
			pw = gfMul(pw, xi)
		}
		if v != 0 {
			continue
		}
		if d == 0 {
			return false
		}
		var o byte
		pw = 1
		for _, c := range omega {
			o ^= gfMul(c, pw)
			pw = gfMul(pw, xi)
		}
		b[pos] ^= gfMul(o, gfInv(d))
		found++
	}
	if found != l {
		return false
	}
	_, clean = synd()
	return clean
}

// ------------------------------------------------------------ texte

const qrAlnum = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

type bitReader struct {
	b   []byte
	pos int
}

func (r *bitReader) left() int { return len(r.b)*8 - r.pos }
func (r *bitReader) read(n int) int {
	v := 0
	for ; n > 0; n-- {
		v <<= 1
		if r.pos < len(r.b)*8 {
			v |= int(r.b[r.pos/8]>>(7-r.pos%8)) & 1
		}
		r.pos++
	}
	return v
}

func qrText(data []byte, version int) (string, error) {
	r := &bitReader{b: data}
	size := func(a, b, c int) int {
		if version < 10 {
			return a
		} else if version < 27 {
			return b
		}
		return c
	}
	var out strings.Builder
	var raw []byte // octets consécutifs, décodés ensemble
	eci := 0
	flush := func() {
		if len(raw) == 0 {
			return
		}
		if utf8.Valid(raw) || eci == 26 {
			out.WriteString(strings.ToValidUTF8(string(raw), "?"))
		} else { // latin-1
			for _, c := range raw {
				out.WriteRune(rune(c))
			}
		}
		raw = nil
	}
	for r.left() >= 4 {
		mode := r.read(4)
		if mode != 4 {
			flush()
		}
		switch mode {
		case 0:
			if out.Len() == 0 {
				return "", errNoQR
			}
			return out.String(), nil
		case 1:
			for n := r.read(size(10, 12, 14)); n > 0; n -= 3 {
				k := min(3, n)
				if r.left() < 1 {
					return "", errNoQR
				}
				v := r.read([]int{0, 4, 7, 10}[k])
				d := []byte{byte('0' + v/100%10), byte('0' + v/10%10), byte('0' + v%10)}
				out.Write(d[3-k:])
			}
		case 2:
			for n := r.read(size(9, 11, 13)); n > 0; n -= 2 {
				if r.left() < 1 {
					return "", errNoQR
				}
				if n == 1 {
					out.WriteByte(qrAlnum[r.read(6)%45])
					break
				}
				v := r.read(11)
				out.WriteByte(qrAlnum[v/45%45])
				out.WriteByte(qrAlnum[v%45])
			}
		case 4:
			n := r.read(size(8, 16, 16))
			if n*8 > r.left() {
				return "", errNoQR
			}
			for ; n > 0; n-- {
				raw = append(raw, byte(r.read(8)))
			}
		case 7:
			eci = r.read(8)
			if eci&0x80 != 0 {
				eci = (eci&0x3f)<<8 | r.read(8)
			}
		case 3: // code en plusieurs parties : lu comme un code seul
			r.read(16)
		case 5, 9: // FNC1
			if mode == 9 {
				r.read(8)
			}
		default: // kanji et modes rares
			return "", errors.New("contenu du QR code non pris en charge")
		}
	}
	flush()
	if out.Len() == 0 {
		return "", errNoQR
	}
	return out.String(), nil
}
