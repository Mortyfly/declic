//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

// ShowPopup : petite fenêtre au premier plan (QR code…), dans son propre processus.
func (p *winPlatform) ShowPopup(url string) {
	if strings.Contains(url, "/basket") { // une seule fenêtre du bac
		if h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(basketTitle))); h != 0 {
			focusWindow(h)
			return
		}
	}
	exe, _ := os.Executable()
	cmd := childCommand(exe, "--popup", url)
	if err := cmd.Start(); err != nil {
		openInEdge(url)
		return
	}
	pAllowSetForeground.Call(uintptr(cmd.Process.Pid))
	start := time.Now()
	go func() {
		if err := cmd.Wait(); err != nil && time.Since(start) < 8*time.Second {
			logf("fenêtre QR indisponible (%v), repli sur Edge", err)
			openInEdge(url)
		}
	}()
}

const basketTitle = "Declic — Bac"

func runPopup(url string) {
	title := "Declic — QR code"
	basket := strings.Contains(url, "/basket")
	if basket {
		title = basketTitle
	}
	runtime.LockOSThread()
	dpi := uintptr(96)
	if err := pGetDpiForSystem.Find(); err == nil {
		dpi, _, _ = pGetDpiForSystem.Call()
	}
	sc := func(v int) uint { return uint(v * int(dpi) / 96) }
	ws := fetchWindowStyle(url, "app")
	ws.Effect = ""
	prepareWebViewTheme(ws)
	wv := newWebView(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir(), "fenetre"),
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  sc(460),
			Height: sc(640),
			IconId: 1,
			Center: true,
		},
	})
	if wv == nil {
		os.Exit(3)
	}
	hwnd := uintptr(wv.Window())
	styleWindow(hwnd, ws)
	if basket {
		placeByBasketTab(hwnd)
	}
	// Toujours devant, pour scanner sans chercher la fenêtre.
	pSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x40) // HWND_TOPMOST, NOSIZE|NOMOVE|SHOWWINDOW
	forceForeground(hwnd)
	_ = wv.Bind("declicClose", func() { wv.Terminate() })
	if basket {
		_ = wv.Bind("declicDrop", func() { wv.Dispatch(func() { basketWindowDrop(wv) }) })
	}
	wv.Navigate(url)
	wv.Run()
	wv.Destroy()
}

// basketWindowDrop : la fenêtre du bac reçoit elle aussi ce qui est glissé. Le
// moteur d'Edge ne donne pas le chemin des fichiers ; Declic prend donc sa
// place sur chacune de ses fenêtres.
func basketWindowDrop(wv webview2.WebView) {
	pOleInitialize.Call(0)
	dir := dataDir()
	secret := loadSecret(dir)
	js := func(f string, v any) {
		b, _ := json.Marshal(v)
		wv.Dispatch(func() { wv.Eval("window." + f + "&&" + f + "(" + string(b) + ")") })
	}
	send := func(v any) {
		b, _ := json.Marshal(v)
		ok, err := forwardBody(dir, secret, "/api/basket", b)
		msg := ""
		if err != nil {
			msg = err.Error()
		} else if !ok {
			msg = T("Declic ne répond pas")
		}
		js("dropDone", msg)
	}
	bt.mu.Lock()
	bt.onOver = func(on bool) { js("dropOver", on) }
	bt.drop = BasketDrop{
		Files: func(p []string) { send(map[string]any{"paths": p}) },
		Text:  func(s string) { send(map[string]any{"text": s}) },
		Image: func(b []byte, name string) {
			p, err := saveBasketImage(dir, b, name)
			if err != nil {
				js("dropDone", err.Error())
				return
			}
			send(map[string]any{"paths": []string{p}})
		},
	}
	bt.mu.Unlock()
	target, top := basketTarget(), uintptr(wv.Window())
	n := 0
	put := func(h uintptr) {
		pRevokeDragDrop.Call(h)
		if hr, _, _ := pRegisterDragDrop.Call(h, target); hr == 0 {
			n++
		}
	}
	put(top)
	pEnumChildWindows.Call(top, syscall.NewCallback(func(h, _ uintptr) uintptr { put(h); return 1 }), 0)
	if n == 0 {
		logf("bac : dépôt impossible dans la fenêtre")
	}
}

// placeByBasketTab ouvre le bac à côté de sa languette, dans le même écran.
func placeByBasketTab(hwnd uintptr) {
	tab, _, _ := pFindWindowW.Call(ptr(utf16p(basketName)), 0)
	if tab == 0 {
		return
	}
	var t, w winRect
	pGetWindowRect.Call(tab, uintptr(unsafe.Pointer(&t)))
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&w)))
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32((t.Left+t.Right)/2))|uintptr(uint32((t.Top+t.Bottom)/2))<<32, 2)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	a := mi.WorkArea
	pw, ph := w.Right-w.Left, w.Bottom-w.Top
	x := max(a[0], min((t.Left+t.Right-pw)/2, a[2]-pw))
	y := max(a[1], min((t.Top+t.Bottom-ph)/2, a[3]-ph))
	pSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, 0x1|0x4|0x10) // NOSIZE|NOZORDER|NOACTIVATE
}

var wifiKeyLine = regexp.MustCompile(`(?mi)^\s*(?:Key Content|Contenu de la cl.|Contenido de la clave|Schl.sselinhalt|Contenuto chiave)\s*:\s*(.+?)\s*$`)

// WifiPassword : mot de passe enregistré par Windows pour ce réseau. Lu
// seulement à la demande (QR code « Wi-Fi »), par l'API de Windows d'abord.
func (p *winPlatform) WifiPassword(ssid string) string {
	if key := wlanPassword(ssid); key != "" {
		return key
	}
	cmd := p.hidden("netsh.exe", "wlan", "show", "profile", "name="+ssid, "key=clear")
	done := make(chan []byte, 1)
	go func() { b, _ := cmd.Output(); done <- b }()
	select {
	case b := <-done:
		if m := wifiKeyLine.FindSubmatch(b); m != nil {
			return strings.TrimSpace(decodeOEM(m[1]))
		}
	case <-time.After(8 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
	return ""
}
