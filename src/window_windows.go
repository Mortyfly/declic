//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

var (
	pFindWindowW        = user32.NewProc("FindWindowW")
	pShowWindow         = user32.NewProc("ShowWindow")
	pIsIconic           = user32.NewProc("IsIconic")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pAllowSetForeground = user32.NewProc("AllowSetForegroundWindow")
	windowMu            sync.Mutex
	windowProc          *exec.Cmd
)

const windowTitle = "Declic"

// findEditorWindow renvoie la fenêtre Declic déjà ouverte, s'il y en a une.
func findEditorWindow() uintptr {
	h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(windowTitle)))
	return h
}

// OpenEditorWindow ouvre la fenêtre Declic (processus séparé avec WebView2).
// Si WebView2 n'est pas disponible, repli sur Edge en mode application.
func (p *winPlatform) OpenEditorWindow(url string) {
	if h := findEditorWindow(); h != 0 {
		focusWindow(h)
		if url != "" {
			// La page lit l'onglet demandé dans l'adresse à chaque ouverture.
			navigateExisting(url)
		}
		return
	}
	windowMu.Lock()
	if windowProc != nil {
		windowMu.Unlock()
		return // une fenêtre est en train de s'ouvrir
	}
	exe, _ := os.Executable()
	cmd := childCommand(exe, "--window", url)
	if err := cmd.Start(); err != nil {
		windowMu.Unlock()
		logf("fenêtre : %v, repli sur Edge", err)
		openInEdge(url)
		return
	}
	pAllowSetForeground.Call(uintptr(cmd.Process.Pid))
	windowProc = cmd
	windowMu.Unlock()
	start := time.Now()
	go func() {
		err := cmd.Wait()
		windowMu.Lock()
		windowProc = nil
		windowMu.Unlock()
		// Échec rapide : WebView2 absent ou cassé → Edge.
		if err != nil && time.Since(start) < 8*time.Second {
			logf("fenêtre WebView2 indisponible (%v), repli sur Edge", err)
			openInEdge(url)
		}
	}()
}

// navigateExisting demande à la fenêtre ouverte d'aller vers un onglet :
// on passe par le serveur local, que la page interroge.
func navigateExisting(url string) {
	if i := indexHash(url); i >= 0 {
		pendingNav.Store(url[i+1:])
	}
}

func indexHash(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '#' {
			return i
		}
	}
	return -1
}

func openInEdge(url string) {
	if err := shellExecute("open", "msedge.exe", "--app="+url+" --window-size=1240,840"); err != nil {
		_ = shellExecute("open", url, "")
	}
}

// runWindow est le point d'entrée du processus « fenêtre ».
func runWindow(url string) {
	runtime.LockOSThread()
	dpi := uintptr(96)
	if err := pGetDpiForSystem.Find(); err == nil {
		dpi, _, _ = pGetDpiForSystem.Call()
	}
	scale := func(v int) uint { return uint(v * int(dpi) / 96) }
	sw, sh := metric(0), metric(1) // SM_CXSCREEN, SM_CYSCREEN
	w, h := scale(1280), scale(860)
	if int32(w) > sw*92/100 {
		w = uint(sw * 92 / 100)
	}
	if int32(h) > sh*90/100 {
		h = uint(sh * 90 / 100)
	}
	ws := fetchWindowStyle(url, "app")
	prepareWebViewTheme(ws)
	wv := newWebView(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir(), "fenetre"),
		WindowOptions: webview2.WindowOptions{
			Title:   windowTitle,
			Width:   w,
			Height:  h,
			IconId:  1,
			Center:  true,
			ExStyle: windowExStyle(ws),
		},
	})
	if wv == nil {
		os.Exit(3)
	}
	wv.SetSize(int(scale(820)), int(scale(560)), webview2.HintMin)
	styleWindow(uintptr(wv.Window()), ws)
	transparentView(wv, ws)
	// Effet de fenêtre en place, et rouvrir la fenêtre pour en changer.
	relaunch := false
	_ = wv.Bind("declicWindowEffect", func() string { return ws.Effect })
	// « Parcourir… » : la boîte de Windows, devant cette fenêtre.
	_ = wv.Bind("declicPickPath", func(kind string) string { return pickPath(uintptr(wv.Window()), kind) })
	_ = wv.Bind("declicRelaunch", func() {
		relaunch = true
		wv.Terminate()
	})
	startWindowRest(wv)
	wv.Navigate(url)
	wv.Run()
	wv.Destroy()
	if relaunch {
		if exe, err := os.Executable(); err == nil {
			_ = exec.Command(exe, os.Args[1:]...).Start()
		}
	}
}

// ---------------------------------------------------------------------------
// Mini-lanceur : petite fenêtre flottante, gardée en mémoire et cachée entre
// deux utilisations pour s'afficher instantanément.

const paletteTitle = "Declic — lanceur"

var (
	pMonitorFromPoint      = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW       = user32.NewProc("GetMonitorInfoW")
	dwmapi                 = syscall.NewLazyDLL("dwmapi.dll")
	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	paletteMu              sync.Mutex
	paletteStarting        time.Time
)

// hidePalette : caché entre deux usages, pour réapparaître aussitôt.
func hidePalette(h uintptr) {
	pShowWindow.Call(h, 0) // SW_HIDE
}

type monitorInfo struct {
	Size              uint32
	Monitor, WorkArea [4]int32
	Flags             uint32
}

// paletteRect place le lanceur dans le tiers haut de l'écran où se trouve la souris.
func paletteRect(w, h int32) (int32, int32) {
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, 2)
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if mon == 0 || func() bool { r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); return r == 0 }() {
		return (metric(0) - w) / 2, metric(1) / 5
	}
	wa := mi.WorkArea
	x := wa[0] + (wa[2]-wa[0]-w)/2
	y := wa[1] + (wa[3]-wa[1])/5
	return x, y
}

func paletteSize() (int32, int32) {
	dpi := uintptr(96)
	if err := pGetDpiForSystem.Find(); err == nil {
		dpi, _, _ = pGetDpiForSystem.Call()
	}
	return int32(700 * dpi / 96), int32(470 * dpi / 96)
}

func placePalette(h uintptr) {
	w, hh := paletteSize()
	x, y := paletteRect(w, hh)
	// HWND_TOPMOST, SWP_SHOWWINDOW | SWP_FRAMECHANGED
	pSetWindowPos.Call(h, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(hh), 0x40|0x20)
	forceForeground(h)
}

// ClosePalette ferme le mini-lanceur gardé en mémoire : il se recrée, avec
// son nouveau thème, à la prochaine ouverture.
func (p *winPlatform) ClosePalette() {
	if h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(paletteTitle))); h != 0 {
		pPostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
	}
}

func (p *winPlatform) ShowPalette(url string) {
	h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(paletteTitle)))
	if h != 0 {
		// Déjà ouvert devant : le même raccourci le referme (comme Spotlight).
		if vis, _, _ := pIsWindowVisible.Call(h); vis != 0 {
			if fg, _, _ := pGetForegroundWindow.Call(); fg == h {
				hidePalette(h)
				return
			}
		}
		// Caché entre deux usages : on l'affiche.
		placePalette(h)
		return
	}
	paletteMu.Lock()
	if time.Since(paletteStarting) < time.Second {
		paletteMu.Unlock()
		return // double appui pendant le démarrage
	}
	paletteStarting = time.Now()
	paletteMu.Unlock()
	p.startPalette(url)
}

// startPalette lance le processus du mini-lanceur.
func (p *winPlatform) startPalette(url string) {
	exe, _ := os.Executable()
	cmd := childCommand(exe, "--palette", url)
	if err := cmd.Start(); err != nil {
		p.OpenEditorWindow(strings.TrimSuffix(url, "palette") + "#shortcuts")
		return
	}
	pAllowSetForeground.Call(uintptr(cmd.Process.Pid))
	start := time.Now()
	go func() {
		err := cmd.Wait()
		if err != nil && time.Since(start) < 8*time.Second {
			logf("mini-lanceur indisponible (%v), ouverture de la fenêtre principale", err)
			p.OpenEditorWindow(strings.TrimSuffix(url, "palette") + "#shortcuts")
		}
	}()
}

// Fenêtre sans barre de titre : toute la fenêtre est zone de contenu, pour
// que le fond flouté de Windows soit uniforme (sinon une bande en haut).
var (
	comctl32           = syscall.NewLazyDLL("comctl32.dll")
	pSetWindowSubclass = comctl32.NewProc("SetWindowSubclass")
	pDefSubclassProc   = comctl32.NewProc("DefSubclassProc")
	paletteView        webview2.WebView
	framelessProc      = syscall.NewCallback(func(hwnd, msg, wparam, lparam, id, ref uintptr) uintptr {
		switch msg {
		case 0x0006: // WM_ACTIVATE : la fenêtre repasse devant (clic, Alt+Tab,
			// retour d'un menu) : le clavier revient au champ de recherche.
			if paletteView != nil && wparam&0xFFFF != 0 {
				webview2.FocusView(paletteView)
				paletteView.Eval(`window.declicFocusInput && window.declicFocusInput()`)
			}
		case 0x0083: // WM_NCCALCSIZE
			if wparam != 0 {
				return 0
			}
		case 0x0047: // WM_WINDOWPOSCHANGED : affichée ou cachée (par ShowWindow
			// comme par SetWindowPos). La vue le sait et se redessine en
			// réapparaissant (pas de carré noir).
			if paletteView != nil && lparam != 0 {
				var flags uint32
				pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&flags)), lparam+32, 4) // WINDOWPOS.flags
				if flags&0x40 != 0 {                                               // SWP_SHOWWINDOW
					paletteAwake()
					_ = webview2.SetVisible(paletteView, true)
					// À chaque ouverture, le champ de recherche est prêt à taper
					// (texte précédent sélectionné : la frappe le remplace).
					webview2.FocusView(paletteView)
					paletteView.Eval(`window.declicFocusSearch && window.declicFocusSearch()`)
				} else if flags&0x80 != 0 { // SWP_HIDEWINDOW
					_ = webview2.SetVisible(paletteView, false)
					paletteSleepSoon()
				}
			}
		}
		r, _, _ := pDefSubclassProc.Call(hwnd, msg, wparam, lparam)
		return r
	})
)

// Sommeil du mini-lanceur : caché depuis une minute, sa vue est endormie
// (WebView2 rend sa mémoire et ne consomme plus rien) ; elle se réveille à
// l'affichage, sans rechargement. Tout se passe sur le fil de la fenêtre.
var (
	paletteSleepTimer *time.Timer
	paletteHiddenGen  int
	paletteNoSleep    bool
)

const paletteSleepAfter = time.Minute

func paletteSleepSoon() {
	if paletteView == nil || paletteNoSleep {
		return
	}
	paletteHiddenGen++
	gen := paletteHiddenGen
	if paletteSleepTimer != nil {
		paletteSleepTimer.Stop()
	}
	wv := paletteView
	paletteSleepTimer = time.AfterFunc(paletteSleepAfter, func() {
		wv.Dispatch(func() {
			if gen != paletteHiddenGen { // réaffiché entre-temps
				return
			}
			if vis, _, _ := pIsWindowVisible.Call(uintptr(wv.Window())); vis != 0 {
				return
			}
			_ = webview2.Suspend(wv)
			// Le processus du lanceur rend aussi sa propre mémoire (elle
			// revient à la demande à l'affichage suivant).
			trimWebView(uintptr(wv.Window()), windowTitle)
		})
	})
}

func paletteAwake() {
	paletteHiddenGen++
	if paletteSleepTimer != nil {
		paletteSleepTimer.Stop()
	}
	if paletteView != nil && !paletteNoSleep {
		webview2.Resume(paletteView)
	}
}

// runPalette est le point d'entrée du processus « mini-lanceur ».
func runPalette(url string) {
	runtime.LockOSThread()
	w, h := paletteSize()
	ws := fetchWindowStyle(url, "launcher")
	paletteNoSleep = ws.KeepAwake
	prepareWebViewTheme(ws)
	wv := newWebView(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir(), "fenetre"),
		WindowOptions: webview2.WindowOptions{
			Title:   paletteTitle,
			Width:   uint(w),
			Height:  uint(h),
			IconId:  1,
			ExStyle: windowExStyle(ws),
			Hidden:  true,       // affichée quand la page est prête
			Style:   0x80000000, // WS_POPUP dès la création : ni barre de titre ni cadre
		},
	})
	if wv == nil {
		os.Exit(3)
	}
	hwnd := uintptr(wv.Window())
	// Fenêtre sans bordure ni bouton dans la barre des tâches, toujours devant.
	pSetWindowLongPtrW.Call(hwnd, uintptr(^uintptr(15)), 0x80000000)                          // GWL_STYLE : WS_POPUP (pas de cadre : fond uniforme)
	pSetWindowLongPtrW.Call(hwnd, uintptr(^uintptr(19)), uintptr(0x80|0x8|windowExStyle(ws))) // GWL_EXSTYLE : TOOLWINDOW | TOPMOST (| sans surface)
	round := uint32(2)                                                                        // DWMWCP_ROUND
	pDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&round)), 4)
	// La vue est prévenue quand la fenêtre apparaît ou se cache (créée
	// cachée, elle ne dessinerait rien sinon : carré blanc ou noir).
	paletteView = wv
	pSetWindowSubclass.Call(hwnd, framelessProc, 1, 0)
	if ws.Effect == "" {
		// Ombre de Windows autour d'une fenêtre sans cadre : un pixel de
		// cadre étendu en bas, couvert par la page.
		margins := [4]int32{0, 0, 0, 1}
		pDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
	}
	// Nouveau cadre pris en compte tout de suite, sans afficher la fenêtre :
	// SWP_NOSIZE | SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE | SWP_FRAMECHANGED
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, 0x1|0x2|0x4|0x10|0x20)
	webview2.ResizeView(wv) // la vue couvre toute la fenêtre, sans bande en haut
	styleWindow(hwnd, ws)
	transparentView(wv, ws)
	// La recherche est devant : elle laisse la fenêtre ouverte ensuite (appli,
	// « Ouvrir avec »…) passer au premier plan plutôt que clignoter derrière.
	_ = wv.Bind("declicAllowFg", func() {
		pAllowSetForeground.Call(^uintptr(0)) // ASFW_ANY
	})
	_ = wv.Bind("declicHide", func() {
		hidePalette(hwnd)
	})
	var shown sync.Once
	show := func() {
		shown.Do(func() {
			wv.Dispatch(func() {
				placePalette(hwnd)
				webview2.FocusView(wv) // le clavier va à la page : la recherche est prête à taper
				wv.Eval(`window.declicFocusSearch && window.declicFocusSearch()`)
			})
		})
	}
	_ = wv.Bind("declicReady", show)
	wv.Navigate(url)
	time.AfterFunc(2500*time.Millisecond, show) // au cas où la page tarde
	wv.Run()
	wv.Destroy()
}
