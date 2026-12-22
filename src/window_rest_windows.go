package main

import (
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

// ---------------------------------------------------------------------------
// Repos de la fenêtre de Declic. Une vue WebView2 continue de dessiner et de
// calculer même quand personne ne la voit : réduite, ou couverte en entier par
// une autre fenêtre (un jeu, un navigateur agrandi).
//
//	couverte : la page se met au repos tout de suite (animations et relevés arrêtés) ;
//	couverte depuis trois minutes : la mémoire de la vue est rendue à Windows, l'image reste ;
//	réduite : la vue s'endort et rend sa mémoire.
//
// Elle se réveille dès qu'un bout de la fenêtre redevient visible, telle
// qu'elle était. Une page qui a quelque chose à finir (minuteur) ne dort pas.

type restState int

const (
	restAwake restState = iota
	restStill
	restTrimmed
	restAsleep
)

const (
	restCheck = time.Second
	restShort = 20 * time.Second // réduite : le temps d'un aller-retour
	restLong  = 3 * time.Minute  // seulement couverte
	restRetry = time.Minute      // sommeil refusé (page occupée)
)

// restNext : l'état voulu, selon ce qu'on voit de la fenêtre et depuis quand
// (hidden : temps passé cachée, 0 si on la voit).
func restNext(iconic, covered, busy bool, hidden time.Duration) restState {
	switch {
	case !iconic && !covered:
		return restAwake
	case busy:
		return restStill
	case iconic && hidden >= restShort:
		return restAsleep
	case hidden >= restLong:
		return restTrimmed
	}
	return restStill
}

type windowRest struct {
	wv      webview2.WebView
	hwnd    uintptr
	busy    atomic.Bool
	state   restState
	since   time.Time // cachée depuis
	refused time.Time
}

// restNow : la surveillance de la fenêtre de ce processus.
var restNow *windowRest

// restProc : réduite, rouverte ou remise devant, la fenêtre réagit sans attendre le prochain regard.
var restProc = syscall.NewCallback(func(hwnd, msg, wparam, lparam, id, ref uintptr) uintptr {
	r, _, _ := pDefSubclassProc.Call(hwnd, msg, wparam, lparam)
	if restNow != nil && (msg == 0x0005 && wparam != 1 || msg == 0x0006 && wparam&0xFFFF != 0) { // WM_SIZE, WM_ACTIVATE
		restNow.wake()
	}
	return r
})

// startWindowRest surveille la fenêtre ; tout se passe sur son fil.
func startWindowRest(wv webview2.WebView) {
	r := &windowRest{wv: wv, hwnd: uintptr(wv.Window())}
	restNow = r
	pSetWindowSubclass.Call(r.hwnd, restProc, 2, 0)
	_ = wv.Bind("declicKeep", func(on bool) { r.busy.Store(on) })
	go func() {
		for {
			time.Sleep(restCheck)
			wv.Dispatch(r.check)
		}
	}()
}

func (r *windowRest) check() {
	i, _, _ := pIsIconic.Call(r.hwnd)
	covered := i == 0 && windowCovered(r.hwnd)
	if i == 0 && !covered {
		r.since = time.Time{}
	} else if r.since.IsZero() {
		r.since = time.Now()
	}
	hidden := time.Duration(0)
	if !r.since.IsZero() {
		hidden = time.Since(r.since)
	}
	want := restNext(i != 0, covered, r.busy.Load(), hidden)
	if want == r.state || want != restAwake && want < r.state {
		return
	}
	switch want {
	case restStill:
		r.wv.Eval("window.declicRest && declicRest(true)")
	case restTrimmed:
		trimWebView(r.hwnd, paletteTitle)
	case restAsleep:
		if time.Since(r.refused) < restRetry {
			return
		}
		_ = webview2.SetVisible(r.wv, false)
		if err := webview2.Suspend(r.wv); err != nil {
			_ = webview2.SetVisible(r.wv, true)
			r.refused = time.Now()
			return
		}
		trimWebView(r.hwnd, paletteTitle)
	case restAwake:
		r.wake()
	}
	r.state = want
}

func (r *windowRest) wake() {
	r.since = time.Time{}
	if r.state == restAwake {
		return
	}
	if r.state == restAsleep {
		webview2.Resume(r.wv)
		_ = webview2.SetVisible(r.wv, true)
	}
	r.state = restAwake
	r.wv.Eval("window.declicRest && declicRest(false)")
}

// trimWebView rend à Windows la mémoire de ce processus et des processus
// WebView2 qui servent la fenêtre. Ils sont communs à la fenêtre et au
// mini-lanceur : rien n'est repris tant que l'autre est à l'écran.
func trimWebView(hwnd uintptr, other string) {
	debug.FreeOSMemory()
	trimWorkingSet()
	if o, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(other))); o != 0 {
		vis, _, _ := pIsWindowVisible.Call(o)
		ic, _, _ := pIsIconic.Call(o)
		if vis != 0 && ic == 0 && !windowCovered(o) {
			return
		}
	}
	child, _, _ := pFindWindowExW.Call(hwnd, 0, ptr(utf16p("Chrome_WidgetWin_0")), 0)
	var root uint32
	pGetWindowThreadProcessId.Call(child, uintptr(unsafe.Pointer(&root)))
	if child == 0 || root == 0 {
		return
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(snap)
	parent, view := map[uint32]uint32{}, map[uint32]bool{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		parent[e.ProcessID] = e.ParentProcessID
		view[e.ProcessID] = strings.EqualFold(syscall.UTF16ToString(e.ExeFile[:]), "msedgewebview2.exe")
	}
	for pid := range view {
		up := pid
		for n := 0; up != root && view[up] && n < 6; n++ { // dessin, réseau… : enfants du navigateur de la vue
			up = parent[up]
		}
		if !view[pid] || up != root {
			continue
		}
		if h, err := syscall.OpenProcess(0x0100, false, pid); err == nil { // PROCESS_SET_QUOTA
			pSetProcessWorkingSetSize.Call(uintptr(h), ^uintptr(0), ^uintptr(0))
			syscall.CloseHandle(h)
		}
	}
}

// windowCovered : aucun des points regardés (une grille de 6 × 5) n'appartient
// à la fenêtre. Écran verrouillé, autre bureau virtuel : couverte aussi.
func windowCovered(hwnd uintptr) bool {
	var w winRect
	if hr, _, _ := pDwmGetWindowAttribute.Call(hwnd, 9, uintptr(unsafe.Pointer(&w)), unsafe.Sizeof(w)); hr != 0 { // DWMWA_EXTENDED_FRAME_BOUNDS
		return false
	}
	dx, dy := w.Right-w.Left, w.Bottom-w.Top
	if dx < 20 || dy < 20 {
		return false
	}
	for y := int32(0); y < 5; y++ {
		for x := int32(0); x < 6; x++ {
			px, py := w.Left+3+(dx-7)*x/5, w.Top+3+(dy-7)*y/4
			h, _, _ := pWindowFromPoint.Call(uintptr(uint32(px)) | uintptr(uint32(py))<<32)
			if h == 0 {
				continue
			}
			if root, _, _ := pGetAncestor.Call(h, 2); root == hwnd { // GA_ROOT
				return false
			}
		}
	}
	return true
}
