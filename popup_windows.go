//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

// ShowPopup : petite fenêtre au premier plan (QR code…), dans son propre processus.
func (p *winPlatform) ShowPopup(url string) {
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "--popup", url)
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

func runPopup(url string) {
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
			Title:  "Déclic — QR code",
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
	// Toujours devant, pour scanner sans chercher la fenêtre.
	pSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x40) // HWND_TOPMOST, NOSIZE|NOMOVE|SHOWWINDOW
	forceForeground(hwnd)
	_ = wv.Bind("declicClose", func() { wv.Terminate() })
	wv.Navigate(url)
	wv.Run()
	wv.Destroy()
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
