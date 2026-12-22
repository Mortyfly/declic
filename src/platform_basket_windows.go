package main

import (
	"encoding/binary"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Languette du bac : une petite fenêtre au bord de l'écran, qui reçoit les
// glisser-déposer (OLE) sans jamais prendre le clavier. Elle s'efface pendant
// un jeu, une vidéo ou une présentation en plein écran.

var (
	pRegisterDragDrop           = ole32.NewProc("RegisterDragDrop")
	pRevokeDragDrop             = ole32.NewProc("RevokeDragDrop")
	pReleaseStgMedium           = ole32.NewProc("ReleaseStgMedium")
	pSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	pInvalidateRect             = user32.NewProc("InvalidateRect")
	pSetTimerBasket             = user32.NewProc("SetTimer")
	pKillTimerBasket            = user32.NewProc("KillTimer")
	pGetGUIThreadInfoBasket     = user32.NewProc("GetGUIThreadInfo")
	pGetClassNameBasket         = user32.NewProc("GetClassNameW")
	pOleUninitialize            = ole32.NewProc("OleUninitialize")
	iidUnknownBasket            = parseGUID("{00000000-0000-0000-C000-000000000046}")
	iidDropTarget               = parseGUID("{00000122-0000-0000-C000-000000000046}")
)

type basketTab struct {
	mu     sync.Mutex
	hwnd   uintptr
	on     bool
	look   BasketLook
	hover  bool       // un dépôt est au-dessus
	drag   bool       // quelque chose se promène au bout de la souris
	onOver func(bool) // fenêtre du bac : elle reçoit aussi les dépôts
	out    bool       // sortie (toujours vrai si elle ne se cache pas)
	size   int        // part sortie, de 0 à 100
	since  time.Time
	armed  bool      // la souris est repartie du bord : il peut rouvrir le bac
	away   time.Time // dernier moment près de la languette
	hidden bool      // jeu ou vidéo en plein écran
	n      int
	drop   BasketDrop
	vtbl   [7]uintptr // IDropTarget
	obj    [1]uintptr // premier mot : pointeur vers vtbl
	fgd    uintptr    // formats « fichier contenu dans l'élément » (image d'un navigateur, pièce jointe)
	fc     uintptr
	png    uintptr
}

var (
	bt         basketTab
	btOnce     sync.Once
	btProcOnce sync.Once
	btProc     uintptr
)

const (
	btW, btH     = 22, 92
	wmBasket     = wmApp + 40 // arrêt
	wmBasketLook = wmApp + 41 // emplacement ou affichage changé
	basketPoll   = 90         // ms entre deux regards sur la souris (languette cachée)
	basketName   = "DeclicBac"
)

func (p *winPlatform) BasketTab(on bool, look BasketLook, d BasketDrop) {
	bt.mu.Lock()
	bt.drop = d
	was, h, moved := bt.on, bt.hwnd, bt.look != look
	bt.on = on
	if on {
		bt.look = look
	}
	bt.mu.Unlock()
	switch {
	case on && !was:
		go runBasketTab()
	case !on && was && h != 0:
		pPostMessageW.Call(h, wmBasket, 0, 0)
	case on && moved && h != 0:
		pPostMessageW.Call(h, wmBasketLook, 0, 0)
	}
}

func (p *winPlatform) BasketCount(n int) {
	bt.mu.Lock()
	bt.n = n
	h := bt.hwnd
	bt.mu.Unlock()
	if h != 0 {
		pInvalidateRect.Call(h, 0, 1)
	}
}

func basketScale(v int32) int32 {
	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		dpi, _, _ = pGetDpiForSystem.Call()
	}
	return v * int32(dpi) / 96
}

// basketScreen : l'écran de la languette, entier et sans la barre des tâches.
func basketScreen(look BasketLook) (all, work box) {
	var pt point // (0, 0) : toujours sur l'écran principal
	if look.Mouse {
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	}
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, 1)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		b := box{0, 0, int(metric(0)), int(metric(1))}
		return b, b
	}
	conv := func(r [4]int32) box { return box{int(r[0]), int(r[1]), int(r[2]), int(r[3])} }
	return conv(mi.Monitor), conv(mi.WorkArea)
}

func basketFull(look BasketLook, area box, big bool) box {
	long, deep := int(basketScale(btH)), int(basketScale(btW))
	if big { // un dépôt approche : elle s'ouvre
		long, deep = long+long/3, deep*2
	}
	return look.rect(area, long, deep)
}

func placeBasketTab(h uintptr) {
	bt.mu.Lock()
	look, hover, size := bt.look, bt.hover || bt.drag, bt.size
	hide := bt.hidden || size == 0
	bt.mu.Unlock()
	_, area := basketScreen(look)
	b := basketFull(look, area, hover)
	if hide { // cachée, mais à sa place : la fenêtre du bac s'ouvre à côté
		pSetWindowPos.Call(h, 0, uintptr(b.X0), uintptr(b.Y0), uintptr(b.X1-b.X0), uintptr(b.Y1-b.Y0), 0x4|0x10|0x80) // NOZORDER, NOACTIVATE, HIDEWINDOW
		return
	}
	// Elle glisse depuis le bord : seule la part sortie existe, pour ne pas
	// déborder sur un écran voisin.
	cut := func(n int) int { return max(1, n*size/100) }
	rad := int(basketScale(14))
	w, hh := b.X1-b.X0, b.Y1-b.Y0
	x0, y0, x1, y1 := 0, 0, w+1, hh+1 // coins arrondis, sauf contre le bord
	switch look.Edge {
	case "left":
		w = cut(w)
		x0, x1 = -rad, w+1
	case "top":
		hh = cut(hh)
		y0, y1 = -rad, hh+1
	case "bottom":
		hh = cut(hh)
		b.Y0 = b.Y1 - hh
		y1 = hh + rad
	default:
		w = cut(w)
		b.X0 = b.X1 - w
		x1 = w + rad
	}
	pSetWindowPos.Call(h, ^uintptr(0), uintptr(b.X0), uintptr(b.Y0), uintptr(w), uintptr(hh), 0x10|0x40) // TOPMOST, NOACTIVATE | SHOWWINDOW
	rgn, _, _ := pCreateRoundRectRgn.Call(uintptr(x0), uintptr(y0), uintptr(x1), uintptr(y1), uintptr(rad), uintptr(rad))
	pSetWindowRgn.Call(h, rgn, 1)
	pInvalidateRect.Call(h, 0, 1)
}

// setBasketLook : nouvel emplacement ou nouvel affichage.
func setBasketLook(h uintptr) {
	bt.mu.Lock()
	hides := bt.look.Show != ""
	bt.out, bt.size, bt.since, bt.armed = !hides, 100, time.Time{}, false
	if hides {
		bt.size = 0
	}
	bt.mu.Unlock()
	if hides {
		pSetTimerBasket.Call(h, 2, basketPoll, 0)
	} else {
		pKillTimerBasket.Call(h, 2)
	}
	placeBasketTab(h)
}

// watchBasketEdge : la languette cachée sort quand la souris touche son coin de
// l'écran, et rentre quand elle s'en éloigne. En affichage « open », le bac
// s'ouvre directement ; avec un fichier au bout de la souris, elle sort
// toujours, pour le recevoir.
func watchBasketEdge(h uintptr) {
	bt.mu.Lock()
	look, out, hover, size, hidden, armed, since := bt.look, bt.out, bt.hover, bt.size, bt.hidden, bt.armed, bt.since
	open := bt.drop.Hover
	bt.mu.Unlock()
	if hidden || look.Show == "" {
		return
	}
	var pt point
	if ok, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return
	}
	x, y, now := int(pt.x), int(pt.y), time.Now()
	all, area := basketScreen(look)
	tab := basketFull(look, area, false)
	touch := look.touched(all, tab, x, y)
	held, _, _ := pGetAsyncKeyState.Call(1)
	drag := held&0x8000 != 0
	// Un fichier, une image ou un texte vient d'être attrapé, n'importe où : la
	// languette sort d'elle-même, pour montrer où le poser.
	carried := drag && shellDragging()
	m := int(basketScale(36))
	near := touch || (out && x >= tab.X0-m && x < tab.X1+m && y >= tab.Y0-m && y < tab.Y1+m)
	if !near {
		armed = true
	}
	switch {
	case !touch:
		since = time.Time{}
	case since.IsZero():
		since = now
	}
	settled := touch && now.Sub(since) >= basketDwell
	fire := false
	if settled && !drag && look.Show == "open" && armed && !out {
		fire, armed = true, false
	}
	want := out || carried
	if settled && (look.Show == "hover" || drag) {
		want = true
	}
	bt.mu.Lock()
	if near || hover || carried {
		bt.away = now
	} else if out && now.Sub(bt.away) > 500*time.Millisecond {
		want = false
	}
	bt.since, bt.armed, bt.out = since, armed, want
	grow := bt.drag != carried
	bt.drag = carried
	bt.mu.Unlock()
	if grow {
		placeBasketTab(h)
	}
	if want != (size > 0) || (want && size < 100) {
		pSetTimerBasket.Call(h, 3, 15, 0)
	}
	if fire && open != nil {
		go open()
	}
}

// shellDragging : un glisser-déposer est en cours, quelle que soit l'appli. Pour
// suivre la souris, Windows la confie à une fenêtre à lui (celle d'OLE) ; l'image
// de ce qui est glissé, elle, n'existe pas partout.
func shellDragging() bool {
	gi := dragThreadInfo{Size: uint32(unsafe.Sizeof(dragThreadInfo{}))}
	if ok, _, _ := pGetGUIThreadInfoBasket.Call(0, uintptr(unsafe.Pointer(&gi))); ok != 0 && gi.Capture != 0 {
		var name [32]uint16
		pGetClassNameBasket.Call(gi.Capture, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if syscall.UTF16ToString(name[:]) == "CLIPBRDWNDCLASS" {
			return true
		}
	}
	h, _, _ := pFindWindowW.Call(ptr(utf16p("SysDragImage")), 0)
	if h == 0 {
		return false
	}
	v, _, _ := pIsWindowVisible.Call(h)
	return v != 0
}

type dragThreadInfo struct {
	Size, Flags                                      uint32
	Active, Focus, Capture, MenuOwner, MoveSize, Car uintptr
	Caret                                            [4]int32
}

const basketDwell = 170 * time.Millisecond // un simple passage ne compte pas

// slideBasket : une image de l'animation de sortie ou de rentrée.
func slideBasket(h uintptr) {
	bt.mu.Lock()
	if bt.out {
		bt.size = min(100, bt.size+(110-bt.size)/3)
	} else {
		bt.size = max(0, bt.size-max(8, bt.size/3))
	}
	done := bt.size == 100 && bt.out || bt.size == 0 && !bt.out
	bt.mu.Unlock()
	if done {
		pKillTimerBasket.Call(h, 3)
	}
	placeBasketTab(h)
}

// basketTarget : l'objet que Windows appelle quand quelque chose est glissé puis
// posé (IDropTarget), un seul par processus.
func basketTarget() uintptr {
	btOnce.Do(func() {
		bt.vtbl = [7]uintptr{
			syscall.NewCallback(func(this uintptr, iid *guid, out *uintptr) uintptr {
				if *iid != iidUnknownBasket && *iid != iidDropTarget {
					*out = 0
					return 0x80004002 // E_NOINTERFACE
				}
				*out = this
				return 0
			}),
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
			syscall.NewCallback(func(this uintptr) uintptr { return 1 }),
			syscall.NewCallback(func(this, data, keys, pt uintptr, effect *uint32) uintptr {
				*effect = basketEffect(*effect)
				setBasketHover(true)
				return 0
			}),
			syscall.NewCallback(func(this, keys, pt uintptr, effect *uint32) uintptr { *effect = basketEffect(*effect); return 0 }),
			syscall.NewCallback(func(this uintptr) uintptr { setBasketHover(false); return 0 }),
			syscall.NewCallback(func(this, data, keys, pt uintptr, effect *uint32) uintptr {
				*effect = basketEffect(*effect)
				setBasketHover(false)
				readDrop(data)
				return 0
			}),
		}
		bt.obj[0] = uintptr(unsafe.Pointer(&bt.vtbl))
		reg := func(n string) uintptr { r, _, _ := pRegisterClipboardFormatW.Call(ptr(utf16p(n))); return r }
		bt.fgd, bt.fc, bt.png = reg("FileGroupDescriptorW"), reg("FileContents"), reg("PNG")
	})
	return uintptr(unsafe.Pointer(&bt.obj))
}

func runBasketTab() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pOleInitialize.Call(0)
	defer pOleUninitialize.Call()
	hinst, _, _ := pGetModuleHandleW.Call(0)
	name := utf16p(basketName)
	target := basketTarget()
	btProcOnce.Do(func() {
		btProc = syscall.NewCallback(basketProc)
		hand, _, _ := pLoadCursorW.Call(0, 32649)
		wc := wndClassExW{lpfnWndProc: btProc, hInstance: hinst, hCursor: hand, lpszClassName: name}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})
	// LAYERED | TOPMOST | TOOLWINDOW | NOACTIVATE
	h, _, err := pCreateWindowExW.Call(0x80000|0x8|0x80|0x08000000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16p("Declic"))), 0x80000000, 0, 0, 10, 10, 0, 0, hinst, 0)
	if h == 0 {
		logf("bac : languette impossible (%v)", err)
		return
	}
	pSetLayeredWindowAttributes.Call(h, 0, 215, 2)
	if hr, _, _ := pRegisterDragDrop.Call(h, target); hr != 0 {
		logf("bac : dépôt impossible (0x%X)", uint32(hr))
	}
	bt.mu.Lock()
	bt.hwnd, bt.hidden = h, false
	stop := !bt.on // coupé pendant le démarrage
	bt.mu.Unlock()
	setBasketLook(h)
	pSetTimerBasket.Call(h, 1, 2000, 0)
	var m msgT
	for !stop {
		if r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); r == 0 || int32(r) == -1 || m.message == wmBasket {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	pRevokeDragDrop.Call(h)
	pDestroyWindow.Call(h)
	bt.mu.Lock()
	bt.hwnd = 0
	again := bt.on && !stop
	bt.mu.Unlock()
	if again { // rallumée entre-temps
		go runBasketTab()
	}
}

// basketEffect : copie ou lien, jamais un déplacement (la source garde tout).
func basketEffect(allowed uint32) uint32 {
	for _, e := range []uint32{1, 4} { // DROPEFFECT_COPY, DROPEFFECT_LINK
		if allowed&e != 0 {
			return e
		}
	}
	return 0
}

func setBasketHover(on bool) {
	bt.mu.Lock()
	h := bt.hwnd
	bt.hover = on
	over := bt.onOver
	bt.mu.Unlock()
	if over != nil {
		over(on)
	}
	if h != 0 {
		placeBasketTab(h)
	}
}

type formatEtc struct {
	Cf     uint16
	Ptd    uintptr
	Aspect uint32
	Index  int32
	Tymed  uint32
}

type stgMedium struct {
	Tymed  uint32
	Handle uintptr
	Unk    uintptr
}

// dropData lit un format de l'élément déposé (mémoire ou flux).
func dropData(data uintptr, cf uintptr, index int32) []byte {
	fe := formatEtc{Cf: uint16(cf), Aspect: 1, Index: index, Tymed: 1 | 4} // HGLOBAL | ISTREAM
	var md stgMedium
	if hr := comCall(data, 3, uintptr(unsafe.Pointer(&fe)), uintptr(unsafe.Pointer(&md))); hr != 0 { // GetData
		return nil
	}
	defer pReleaseStgMedium.Call(uintptr(unsafe.Pointer(&md)))
	switch md.Tymed {
	case 1:
		return globalBytes(md.Handle)
	case 4:
		var out []byte
		buf := make([]byte, 1<<16)
		for len(out) < 64<<20 {
			var n uint32
			hr := comCall(md.Handle, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n))) // IStream::Read
			out = append(out, buf[:n]...)
			if n == 0 || int32(hr) < 0 {
				break
			}
		}
		return out
	}
	return nil
}

func readDrop(data uintptr) {
	bt.mu.Lock()
	d := bt.drop
	bt.mu.Unlock()
	if d.Files == nil {
		return
	}
	if files := parseDropFiles(dropData(data, cfHDrop, -1)); len(files) > 0 {
		go d.Files(files)
		return
	}
	// Image d'une page web, pièce jointe : le contenu voyage avec l'élément.
	if g := dropData(data, bt.fgd, -1); len(g) >= 4+592 {
		n := min(int(binary.LittleEndian.Uint32(g)), 20, (len(g)-4)/592)
		got := false
		for i := range n {
			raw := g[4+592*i+72 : 4+592*(i+1)]
			var u []uint16
			for j := 0; j+1 < len(raw); j += 2 {
				c := binary.LittleEndian.Uint16(raw[j:])
				if c == 0 {
					break
				}
				u = append(u, c)
			}
			if b := dropData(data, bt.fc, int32(i)); len(b) > 0 {
				got = true
				name := string(utf16.Decode(u))
				go d.Image(b, name)
			}
		}
		if got {
			return
		}
	}
	if b := dropData(data, 13, -1); len(b) > 1 { // CF_UNICODETEXT
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		if s := strings.TrimRight(syscall.UTF16ToString(u), "\x00"); strings.TrimSpace(s) != "" {
			go d.Text(s)
			return
		}
	}
	b := dropData(data, bt.png, -1)
	if len(b) == 0 {
		if dib := dropData(data, 8, -1); len(dib) > 0 {
			b, _ = dibToPNG(dib)
		}
	}
	if len(b) > 0 {
		go d.Image(b, "")
	}
}

func basketProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x000F: // WM_PAINT
		paintBasket(h)
		return 0
	case 0x0021: // WM_MOUSEACTIVATE
		return 3
	case 0x0202: // WM_LBUTTONUP
		bt.mu.Lock()
		f := bt.drop.Click
		bt.mu.Unlock()
		if f != nil {
			go f()
		}
		return 0
	case 0x007E, 0x001A: // WM_DISPLAYCHANGE, WM_SETTINGCHANGE (barre des tâches déplacée)
		placeBasketTab(h)
	case wmBasketLook:
		setBasketLook(h)
		return 0
	case 0x0113: // WM_TIMER
		switch wp {
		case 2:
			watchBasketEdge(h)
			return 0
		case 3:
			slideBasket(h)
			return 0
		}
		var q int32
		hr, _, _ := pSHQueryUserNote.Call(uintptr(unsafe.Pointer(&q)))
		hide := hr == 0 && q >= 2 && q <= 4
		bt.mu.Lock()
		change := hide != bt.hidden || (bt.look.Mouse && bt.look.Show == "")
		bt.hidden = hide
		bt.mu.Unlock()
		if change {
			placeBasketTab(h)
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}

func paintBasket(h uintptr) {
	bt.mu.Lock()
	n, hover := bt.n, bt.hover
	flat := bt.look.Edge == "top" || bt.look.Edge == "bottom"
	bt.mu.Unlock()
	var ps paintStruct
	dc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
	var r winRect
	pGetWindowClient.Call(h, uintptr(unsafe.Pointer(&r)))
	bg, fg := uintptr(0x24282B), uintptr(0xEDF2F4)
	if n > 0 || hover {
		bg, fg = 0x136AFF, 0x06121E // orange de Declic, texte foncé
	}
	br, _, _ := pCreateSolidBrush.Call(bg)
	pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
	pSetBkMode.Call(dc, 1)
	pSetTextColor.Call(dc, fg)
	text := func(s, face string, size int32, rc winRect) {
		f, _, _ := pCreateFontW.Call(uintptr(-basketScale(size)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16p(face))))
		old, _, _ := pSelectObject.Call(dc, f)
		u := syscall.StringToUTF16(s)
		pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), 0x25) // CENTER | VCENTER | SINGLELINE
		pSelectObject.Call(dc, old)
		pDeleteObject.Call(f)
	}
	if n == 0 {
		text("\uE7B8", "Segoe MDL2 Assets", 13, r)
		return
	}
	if flat { // couchée : l'icône puis le nombre, côte à côte
		mid := r.Right / 2
		text("\uE7B8", "Segoe MDL2 Assets", 13, winRect{mid - basketScale(26), 0, mid, r.Bottom})
		text(itoa(n), "Segoe UI", 12, winRect{mid, 0, mid + basketScale(24), r.Bottom})
		return
	}
	mid := r.Bottom / 2
	text("\uE7B8", "Segoe MDL2 Assets", 13, winRect{0, mid - basketScale(26), r.Right, mid})
	text(itoa(n), "Segoe UI", 12, winRect{0, mid, r.Right, mid + basketScale(22)})
}
