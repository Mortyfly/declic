package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Écran : texte et position de chaque mot, boutons retrouvés par leur nom
// (UI Automation, l'interface d'accessibilité de Windows), capture d'images en
// continu et vidéo MP4 (Media Foundation, l'encodeur fourni avec Windows).

// ------------------------------------------------------------ mots reconnus

const ocrWordsTail = `
$n = 0
$rows = @(foreach ($l in $result.Lines) { foreach ($w in $l.Words) { $r = $w.BoundingRect; '{0} {1} {2} {3} {4} {5}' -f $n, [int]$r.X, [int]$r.Y, [int]$r.Width, [int]$r.Height, $w.Text }; $n++ })
[Console]::Out.Write(($rows -join "` + "`" + `n"))
`

func (p *winPlatform) OCRWords(path string) ([]OCRWord, error) {
	head := ocrScript[:strings.Index(ocrScript, "$lines = @(")]
	out, err := p.runPS("$path = "+psQuote(filepath.FromSlash(path))+"\n"+head+ocrWordsTail, 90*time.Second)
	if err != nil {
		return nil, fmt.Errorf("reconnaissance de texte impossible : %v", err)
	}
	var words []OCRWord
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.SplitN(l, " ", 6)
		if len(f) < 6 {
			continue
		}
		var n [5]int
		for i := range n {
			n[i], _ = strconv.Atoi(f[i])
		}
		words = append(words, OCRWord{Line: n[0], X: n[1], Y: n[2], W: n[3], H: n[4], Text: f[5]})
	}
	return words, nil
}

// ------------------------------------------------------------ boutons par leur nom

var (
	oleaut32          = syscall.NewLazyDLL("oleaut32.dll")
	pSysAllocString   = oleaut32.NewProc("SysAllocString")
	pSysFreeString    = oleaut32.NewProc("SysFreeString")
	pSysStringLen     = oleaut32.NewProc("SysStringLen")
	clsidCUIAutomaton = parseGUID("{FF48DBA4-60EF-4201-AA87-54103EEF594E}")
	iidIUIAutomation  = parseGUID("{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}")
)

type comVariant struct {
	vt  uint16
	_   [3]uint16
	val uintptr
	_   uintptr
}

// withUIA prépare UI Automation sur un fil à part ; au-delà de max, une appli
// qui ne répond pas ne bloque pas le raccourci.
func withUIA(limit time.Duration, f func(ua uintptr) error) error {
	done := make(chan error, 1)
	go func() {
		done <- onCOMThread(func() error {
			var ua uintptr
			if r, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomaton)), 0, 1, uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&ua))); r != 0 || ua == 0 {
				return errors.New(T("accessibilité de Windows indisponible"))
			}
			defer comRelease(ua)
			return f(ua)
		})
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		return errors.New(T("l'appli ne répond pas"))
	}
}

func bstrText(b uintptr) string {
	if b == 0 {
		return ""
	}
	defer pSysFreeString.Call(b)
	n, _, _ := pSysStringLen.Call(b)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n)
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), b, n*2)
	return syscall.UTF16ToString(buf)
}

const (
	uiaPropPID  = 30002
	uiaPropName = 30005
)

type uiaElem uintptr

func (e uiaElem) str(i int) string {
	var b uintptr
	if comCall(uintptr(e), i, uintptr(unsafe.Pointer(&b))) != 0 {
		return ""
	}
	return bstrText(b)
}

func (e uiaElem) int32(i int) int32 {
	var v int32
	comCall(uintptr(e), i, uintptr(unsafe.Pointer(&v)))
	return v
}

func (e uiaElem) name() string   { return e.str(23) }        // get_CurrentName
func (e uiaElem) kind() int32    { return e.int32(21) }      // get_CurrentControlType
func (e uiaElem) enabled() bool  { return e.int32(28) != 0 } // get_CurrentIsEnabled
func (e uiaElem) password() bool { return e.int32(35) != 0 } // get_CurrentIsPassword
func (e uiaElem) hidden() bool   { return e.int32(38) != 0 } // get_CurrentIsOffscreen
func (e uiaElem) release()       { comRelease(uintptr(e)) }

func (e uiaElem) rect() winRect {
	var r winRect
	comCall(uintptr(e), 43, uintptr(unsafe.Pointer(&r))) // get_CurrentBoundingRectangle
	return r
}

func (e uiaElem) pattern(id int) uintptr {
	var p uintptr
	if comCall(uintptr(e), 16, uintptr(id), uintptr(unsafe.Pointer(&p))) != 0 { // GetCurrentPattern
		return 0
	}
	return p
}

// uiaClickable : ce sur quoi un clic a un sens (bouton, case, lien, menu…).
func uiaClickable(kind int32) bool {
	switch kind {
	case 50000, 50002, 50003, 50005, 50007, 50011, 50013, 50019, 50024, 50031, 50029:
		return true
	}
	return false
}

func uiaParent(ua uintptr, e uiaElem) uiaElem {
	var walker, p uintptr
	if comCall(ua, 14, uintptr(unsafe.Pointer(&walker))) != 0 || walker == 0 { // ControlViewWalker
		return 0
	}
	defer comRelease(walker)
	comCall(walker, 3, uintptr(e), uintptr(unsafe.Pointer(&p))) // GetParentElement
	return uiaElem(p)
}

// clickableAround : l'élément, ou le bouton qui le contient (texte dans un bouton).
func clickableAround(ua uintptr, e uiaElem) uiaElem {
	comCall(uintptr(e), 1) // AddRef
	cur := e
	for i := 0; i < 4 && cur != 0; i++ {
		if uiaClickable(cur.kind()) {
			return cur
		}
		up := uiaParent(ua, cur)
		cur.release()
		cur = up
	}
	if cur != 0 {
		cur.release()
	}
	return 0
}

// uiaFind : les éléments d'une fenêtre dont le nom convient.
func uiaFind(ua uintptr, root uiaElem, prop int, v comVariant, flags, scope uintptr, f func(uiaElem) bool) {
	var cond, arr uintptr
	hr := uintptr(0)
	if flags == 0 {
		hr = comCall(ua, 23, uintptr(prop), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&cond))) // CreatePropertyCondition
	} else {
		hr = comCall(ua, 24, uintptr(prop), uintptr(unsafe.Pointer(&v)), flags, uintptr(unsafe.Pointer(&cond))) // CreatePropertyConditionEx
	}
	if hr != 0 || cond == 0 {
		return
	}
	defer comRelease(cond)
	if comCall(uintptr(root), 6, scope, cond, uintptr(unsafe.Pointer(&arr))) != 0 || arr == 0 { // FindAll
		return
	}
	defer comRelease(arr)
	var n int32
	comCall(arr, 3, uintptr(unsafe.Pointer(&n)))
	for i := int32(0); i < n && i < 300; i++ {
		var e uintptr
		if comCall(arr, 4, uintptr(i), uintptr(unsafe.Pointer(&e))) != 0 || e == 0 {
			continue
		}
		stop := f(uiaElem(e))
		comRelease(e)
		if stop {
			return
		}
	}
}

func (p *winPlatform) ClickNamed(process, name string) (string, error) {
	h := uintptr(0)
	if proc := normProc(process); proc != "" {
		if l := visibleWindowsOf(proc); len(l) > 0 {
			h = l[0]
		} else {
			return "", fmt.Errorf(T("aucune fenêtre ouverte pour %s"), proc)
		}
	} else if h = targetWindow(); h == 0 {
		return "", errors.New(T("aucune fenêtre active"))
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	clicked := ""
	err := withUIA(15*time.Second, func(ua uintptr) error {
		// La fenêtre d'abord, puis les autres du même programme (menus, boîtes).
		var roots []uiaElem
		defer func() {
			for _, r := range roots {
				r.release()
			}
		}()
		var win, desk uintptr
		if comCall(ua, 6, h, uintptr(unsafe.Pointer(&win))) == 0 && win != 0 { // ElementFromHandle
			roots = append(roots, uiaElem(win))
		}
		if comCall(ua, 5, uintptr(unsafe.Pointer(&desk))) == 0 && desk != 0 { // GetRootElement
			defer comRelease(desk)
			uiaFind(ua, uiaElem(desk), uiaPropPID, comVariant{vt: 3, val: uintptr(pid)}, 0, 2, func(e uiaElem) bool {
				if uintptr(e.int32(36)) != h { // pas deux fois la même fenêtre
					comCall(uintptr(e), 1)
					roots = append(roots, e)
				}
				return len(roots) > 8
			})
		}
		text, _, _ := pSysAllocString.Call(uintptr(unsafe.Pointer(utf16p(name))))
		defer pSysFreeString.Call(text)
		var best uiaElem
		defer func() { best.release() }()
		for _, flags := range []uintptr{1, 3} { // sans majuscules ; puis « contient »
			for _, root := range roots {
				uiaFind(ua, root, uiaPropName, comVariant{vt: 8, val: text}, flags, 4, func(e uiaElem) bool {
					if e.hidden() || !e.enabled() {
						return false
					}
					if c := clickableAround(ua, e); c != 0 {
						best.release()
						best, clicked = c, firstNonEmpty(c.name(), e.name())
						return true
					}
					return false
				})
				if best != 0 {
					return uiaActivate(h, best)
				}
			}
		}
		return fmt.Errorf(T("aucun bouton « %s » dans cette fenêtre"), name)
	})
	return clicked, err
}

// uiaActivate actionne l'élément : par l'accessibilité, sinon par un clic.
func uiaActivate(win uintptr, e uiaElem) error {
	for _, k := range []struct{ id, method int }{{10000, 3}, {10010, 3}, {10015, 3}, {10005, 3}} { // Invoke, Select, Toggle, Expand
		if pat := e.pattern(k.id); pat != 0 {
			hr := comCall(pat, k.method)
			comRelease(pat)
			if hr == 0 {
				return nil
			}
		}
	}
	r := e.rect()
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return errors.New(T("bouton trouvé, mais il ne réagit pas"))
	}
	focusWindow(win)
	time.Sleep(120 * time.Millisecond)
	_, err := plat.Mouse("click", int(r.Left+r.Right)/2, int(r.Top+r.Bottom)/2, 1)
	return err
}

// ------------------------------------------------------------ images de l'écran

var (
	pCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	pGetCursorInfo    = user32.NewProc("GetCursorInfo")
	pDrawIconEx       = user32.NewProc("DrawIconEx")
)

func (p *winPlatform) LockThread() func() {
	runtime.LockOSThread()
	r, _, _ := pCoInitializeEx.Call(0, 0)
	return func() {
		if r == 0 || r == 1 {
			pCoUninitialize.Call()
		}
		runtime.UnlockOSThread()
	}
}

type gdiGrabber struct {
	screen, mem, bmp, old uintptr
	x, y, w, h            int32
	bits                  uintptr
	buf                   []byte
}

func (p *winPlatform) ScreenGrabber(x, y, w, h int) (ScreenGrabber, error) {
	if w == 0 || h == 0 { // écran principal
		x, y, w, h = 0, 0, int(metric(0)), int(metric(1))
	} else { // repère de CaptureScreenPNG → coordonnées de Windows, dans l'écran
		vx, vy, vw, vh := int(metric(smXVirtualScreen)), int(metric(smYVirtualScreen)), int(metric(smCxVirtualScr)), int(metric(smCyVirtualScr))
		x1, y1 := min(x+w, vw), min(y+h, vh)
		x, y = max(0, x), max(0, y)
		w, h = x1-x, y1-y
		x, y = x+vx, y+vy
	}
	w, h = w&^1, h&^1 // l'encodeur vidéo veut des dimensions paires
	if w < 16 || h < 16 {
		return nil, errors.New(T("fenêtre hors de l'écran"))
	}
	g := &gdiGrabber{x: int32(x), y: int32(y), w: int32(w), h: int32(h), buf: make([]byte, w*h*4)}
	g.screen, _, _ = pGetDC.Call(0)
	g.mem, _, _ = pCreateCompatibleDC.Call(g.screen)
	bi := bitmapInfo{Header: bitmapInfoHeader{Width: g.w, Height: -g.h, Planes: 1, BitCount: 32}}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	g.bmp, _, _ = pCreateDIBSection.Call(g.mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&g.bits)), 0, 0)
	if g.bmp == 0 || g.bits == 0 {
		g.Close()
		return nil, errors.New("capture impossible")
	}
	g.old, _, _ = pSelectObject.Call(g.mem, g.bmp)
	return g, nil
}

func (g *gdiGrabber) Size() (int, int) { return int(g.w), int(g.h) }

func (g *gdiGrabber) Grab() ([]byte, error) {
	if r, _, _ := pBitBlt.Call(g.mem, 0, 0, uintptr(g.w), uintptr(g.h), g.screen, uintptr(g.x), uintptr(g.y), srcCopy|captureBlt); r == 0 {
		// Écran verrouillé ou demande d'administrateur : la dernière image reste.
		return g.buf, nil
	}
	g.drawCursor()
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&g.buf[0])), g.bits, uintptr(len(g.buf)))
	return g.buf, nil
}

func (g *gdiGrabber) drawCursor() {
	ci := struct {
		Size, Flags uint32
		Cursor      uintptr
		Pt          point
	}{}
	ci.Size = uint32(unsafe.Sizeof(ci))
	if r, _, _ := pGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); r == 0 || ci.Flags&1 == 0 || ci.Cursor == 0 {
		return
	}
	ii := struct {
		Icon         uint32
		HotX, HotY   uint32
		Mask, Colour uintptr
	}{}
	if r, _, _ := pGetIconInfo.Call(ci.Cursor, uintptr(unsafe.Pointer(&ii))); r != 0 {
		if ii.Mask != 0 {
			pDeleteObject.Call(ii.Mask)
		}
		if ii.Colour != 0 {
			pDeleteObject.Call(ii.Colour)
		}
	}
	x, y := ci.Pt.x-g.x-int32(ii.HotX), ci.Pt.y-g.y-int32(ii.HotY)
	pDrawIconEx.Call(g.mem, uintptr(x), uintptr(y), ci.Cursor, 0, 0, 0, 0, 3) // DI_NORMAL
}

func (g *gdiGrabber) Close() {
	if g.old != 0 {
		pSelectObject.Call(g.mem, g.old)
	}
	if g.bmp != 0 {
		pDeleteObject.Call(g.bmp)
	}
	if g.mem != 0 {
		pDeleteDC.Call(g.mem)
	}
	if g.screen != 0 {
		pReleaseDC.Call(0, g.screen)
	}
}

// ------------------------------------------------------------ vidéo MP4 (H.264)

var (
	pMFCreateSample            = mfplat.NewProc("MFCreateSample")
	pMFCreateMemoryBuffer      = mfplat.NewProc("MFCreateMemoryBuffer")
	pMFCreateSinkWriterFromURL = mfreadwrite.NewProc("MFCreateSinkWriterFromURL")

	mfMajorType   = parseGUID("{48EBA18E-F8C9-4687-BF11-0A74C9F96A8F}")
	mfSubtype     = parseGUID("{F7E34C9A-42E8-4714-B74B-CB29D72C35E5}")
	mfBitrate     = parseGUID("{20332624-FB0D-4D9E-BD0D-CBF6786C102E}")
	mfInterlace   = parseGUID("{E2724BB8-E676-4806-B4B2-A8D6EFB44CCD}")
	mfFrameSize   = parseGUID("{1652C33D-D6B2-4012-B834-72030849A37D}")
	mfFrameRate   = parseGUID("{C459A2E8-3D2C-4E44-B132-FEE5156C7BB0}")
	mfPixelAspect = parseGUID("{C6376A1E-8D0A-4027-BE45-6D9A0AD39BB6}")
	mfStride      = parseGUID("{644B4E48-1E02-4516-B0EB-C01CA9D49AC6}")
	mfVideo       = parseGUID("{73646976-0000-0010-8000-00AA00389B71}")
	mfH264        = parseGUID("{34363248-0000-0010-8000-00AA00389B71}")
	mfRGB32       = parseGUID("{00000016-0000-0010-8000-00AA00389B71}")
)

type mfWriter struct {
	sink    uintptr
	stream  uint32
	size    int
	fps     int
	written int
}

func hrErr(what string, hr uintptr) error { return fmt.Errorf("%s (0x%X)", what, uint32(hr)) }

func (p *winPlatform) VideoWriter(path string, w, h, fps int) (VideoWriter, error) {
	if mfplat.Load() != nil || mfreadwrite.Load() != nil {
		return nil, errors.New(T("l'encodeur vidéo de Windows est absent (édition N) : choisir le format GIF"))
	}
	if err := startMF(); err != nil { // partagé avec la lecture des sons, jamais refermé
		return nil, err
	}
	v := &mfWriter{size: w * h * 4, fps: fps}
	fail := func(what string, hr uintptr) (VideoWriter, error) {
		comRelease(v.sink)
		return nil, hrErr(what, hr)
	}
	if hr, _, _ := pMFCreateSinkWriterFromURL.Call(uintptr(unsafe.Pointer(utf16p(path))), 0, 0, uintptr(unsafe.Pointer(&v.sink))); hr != 0 {
		return fail("fichier vidéo", hr)
	}
	pair := func(a, b int) uintptr { return uintptr(uint64(a)<<32 | uint64(uint32(b))) }
	mediaType := func(sub *guid) uintptr {
		var t uintptr
		pMFCreateMediaType.Call(uintptr(unsafe.Pointer(&t)))
		comCall(t, 24, uintptr(unsafe.Pointer(&mfMajorType)), uintptr(unsafe.Pointer(&mfVideo))) // SetGUID
		comCall(t, 24, uintptr(unsafe.Pointer(&mfSubtype)), uintptr(unsafe.Pointer(sub)))
		comCall(t, 21, uintptr(unsafe.Pointer(&mfInterlace)), 2) // SetUINT32 : progressif
		comCall(t, 22, uintptr(unsafe.Pointer(&mfFrameSize)), pair(w, h))
		comCall(t, 22, uintptr(unsafe.Pointer(&mfFrameRate)), pair(fps, 1))
		comCall(t, 22, uintptr(unsafe.Pointer(&mfPixelAspect)), pair(1, 1))
		return t
	}
	out := mediaType(&mfH264)
	defer comRelease(out)
	rate := max(1_500_000, min(16_000_000, w*h*fps/10)) // texte net, fichier raisonnable
	comCall(out, 21, uintptr(unsafe.Pointer(&mfBitrate)), uintptr(rate))
	if hr := comCall(v.sink, 3, out, uintptr(unsafe.Pointer(&v.stream))); hr != 0 { // AddStream
		return fail("format vidéo", hr)
	}
	in := mediaType(&mfRGB32)
	defer comRelease(in)
	comCall(in, 21, uintptr(unsafe.Pointer(&mfStride)), uintptr(uint32(w*4))) // de haut en bas
	if hr := comCall(v.sink, 4, uintptr(v.stream), in, 0); uint32(hr) != 0 {  // SetInputMediaType
		return fail("format des images", hr)
	}
	if hr := comCall(v.sink, 5); uint32(hr) != 0 { // BeginWriting
		return fail("début de la vidéo", hr)
	}
	return v, nil
}

func (v *mfWriter) Frame(b []byte, at time.Duration) error {
	var buf, sample, data uintptr
	if hr, _, _ := pMFCreateMemoryBuffer.Call(uintptr(v.size), uintptr(unsafe.Pointer(&buf))); hr != 0 {
		return hrErr("mémoire vidéo", hr)
	}
	defer comRelease(buf)
	if hr := comCall(buf, 3, uintptr(unsafe.Pointer(&data)), 0, 0); uint32(hr) != 0 { // Lock
		return hrErr("mémoire vidéo", hr)
	}
	pRtlMoveMemory.Call(data, uintptr(unsafe.Pointer(&b[0])), uintptr(v.size))
	comCall(buf, 4)
	comCall(buf, 6, uintptr(v.size)) // SetCurrentLength
	pMFCreateSample.Call(uintptr(unsafe.Pointer(&sample)))
	defer comRelease(sample)
	comCall(sample, 42, buf)                                                  // AddBuffer
	comCall(sample, 36, uintptr(at/100))                                      // SetSampleTime, en 100 ns
	comCall(sample, 38, uintptr(10_000_000/int64(v.fps)))                     // SetSampleDuration
	if hr := comCall(v.sink, 6, uintptr(v.stream), sample); uint32(hr) != 0 { // WriteSample
		return hrErr("image de la vidéo", hr)
	}
	v.written++
	return nil
}

func (v *mfWriter) Close() error {
	hr := comCall(v.sink, 11) // Finalize
	comRelease(v.sink)
	if uint32(hr) != 0 {
		return hrErr("fin de la vidéo", hr)
	}
	return nil
}
