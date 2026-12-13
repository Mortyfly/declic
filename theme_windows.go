package main

import (
	"encoding/json"
	"fmt"
	"github.com/jchv/go-webview2/pkg/edge"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows/registry"
)

// Thème de Windows : clair ou sombre, et couleur d'accent choisie par
// l'utilisateur. Declic s'y aligne comme une application native.

func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

// systemAccent renvoie les teintes d'accent utilisées par Windows 11 :
// « Dark1 » sur fond clair et « Light2 » sur fond sombre.
func systemAccent() (light, dark string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue("AccentPalette")
	if err != nil || len(b) < 32 {
		return "", ""
	}
	// 8 couleurs RGBA : Light3, Light2, Light1, Base, Dark1, Dark2, Dark3, (gris).
	hex := func(i int) string { return fmt.Sprintf("#%02x%02x%02x", b[i*4], b[i*4+1], b[i*4+2]) }
	return hex(4), hex(1)
}

func windowsBuild() uint32 {
	var v osVersionInfo
	v.Size = uint32(unsafe.Sizeof(v))
	pRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	return v.Build
}

// effectSupported : fond de fenêtre flouté possible. Uniquement par les
// fonctions documentées de Windows 11 22H2 et plus (fonds « système »
// acrylique et Mica) ; ailleurs, le thème reste opaque.
func effectSupported() bool { return windowsBuild() >= 22621 }

// defaultWindowStyle : sans thème, la fenêtre suit Windows.
func defaultWindowStyle() WindowStyle {
	if systemDark() {
		return WindowStyle{Dark: true, BG: "#202020"}
	}
	return WindowStyle{BG: "#f3f3f3"}
}

// fetchWindowStyle demande au processus principal le style de la fenêtre
// (thème choisi) ; à défaut, celui de Windows.
func fetchWindowStyle(pageURL, target string) WindowStyle {
	ws := defaultWindowStyle()
	u, err := url.Parse(pageURL)
	if err != nil || u.Host == "" {
		return ws
	}
	cl := &http.Client{Timeout: 600 * time.Millisecond}
	r, err := cl.Get(u.Scheme + "://" + u.Host + "/theme/window?for=" + target)
	if err != nil {
		return ws
	}
	defer r.Body.Close()
	var got WindowStyle
	if r.StatusCode != 200 || json.NewDecoder(r.Body).Decode(&got) != nil || !hexColor.MatchString(got.BG) {
		return ws
	}
	if got.Effect != "" && !effectSupported() {
		got.Effect = ""
	}
	return got
}

// prepareWebViewTheme : fond de la vue avant le chargement de la page (pas
// d'éclair blanc en sombre), transparent quand la fenêtre est floutée.
// wsExNoRedirectionBitmap : la fenêtre n'a pas de surface à elle ; seule
// la page (transparente) se pose sur le fond flouté de Windows.
const wsExNoRedirectionBitmap = 0x00200000

// windowExStyle : styles étendus à la création de la fenêtre.
func windowExStyle(ws WindowStyle) uint32 {
	if ws.Effect != "" {
		return wsExNoRedirectionBitmap
	}
	return 0
}

// leanWebView : la vue n'affiche que les pages de Declic (adresse locale) ;
// les services d'Edge qui n'y servent à rien (mises à jour de composants,
// réseau de fond, filtre des sites, lecteur PDF) ne sont pas lancés : moins
// de mémoire et aucune activité de fond. Un réglage déjà posé est respecté.
func leanWebView() {
	if os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") != "" || os.Getenv("DECLIC_WV_RETRY") != "" {
		return
	}
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS",
		"--disable-background-networking --disable-component-update --disable-domain-reliability --no-first-run "+
			"--disable-features=msSmartScreenProtection,msWebOOUI,msPdfOOUI")
}

// newWebView crée la vue. Si WebView2 refuse alors que les réglages allégés
// sont en place (une fenêtre de Declic d'une version précédente tourne encore
// avec d'autres réglages), la fenêtre se relance une fois sans eux.
func newWebView(o webview2.WebViewOptions) webview2.WebView {
	edge.OnCreateFailed = func(code uintptr) {
		if os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS") == "" || os.Getenv("DECLIC_WV_RETRY") != "" {
			return
		}
		exe, err := os.Executable()
		if err != nil {
			return
		}
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), "DECLIC_WV_RETRY=1", "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=")
		if cmd.Start() == nil {
			os.Exit(0)
		}
	}
	return webview2.NewWithOptions(o)
}

func prepareWebViewTheme(ws WindowStyle) {
	leanWebView()
	if ws.Effect != "" {
		_ = os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "00000000")
		return
	}
	_ = os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF"+strings.ToUpper(strings.TrimPrefix(ws.BG, "#")))
}

var (
	pDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	pDwmEnableBlurBehindWindow    = dwmapi.NewProc("DwmEnableBlurBehindWindow")
	pCreateRectRgn                = gdi32.NewProc("CreateRectRgn")
)

// transparentView : la vue elle-même laisse voir le fond flouté (en plus de
// la variable d'environnement, lue seulement à la création du navigateur).
func transparentView(wv webview2.WebView, ws WindowStyle) {
	if ws.Effect == "" {
		return
	}
	hr, back, err := webview2.SetBackgroundColor(wv, 0, 0, 0, 0)
	logf("vue transparente : %#x, fond relu %#08x, %v", uint32(hr), back, err)
}

// styleWindow : barre de titre claire ou sombre, couleur de légende assortie
// au fond, ou fond flouté de Windows 11 (acrylique, Mica) sous la page.
func styleWindow(hwnd uintptr, ws WindowStyle) {
	if hwnd == 0 {
		return
	}
	dark := uint32(0)
	if ws.Dark {
		dark = 1
	}
	pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) // DWMWA_USE_IMMERSIVE_DARK_MODE
	if ws.Effect != "" {
		// La fenêtre accepte la transparence de ses pixels (comme Tauri) :
		// région de flou vide, puis l'effet lui-même.
		rgn, _, _ := pCreateRectRgn.Call(0, 0, ^uintptr(0), ^uintptr(0)) // région vide (0,0,-1,-1)
		bb := struct {
			Flags      uint32
			Enable     int32
			Rgn        uintptr
			Transition int32
		}{Flags: 0x1 | 0x2, Enable: 1, Rgn: rgn} // DWM_BB_ENABLE | DWM_BB_BLURREGION
		hr1, _, _ := pDwmEnableBlurBehindWindow.Call(hwnd, uintptr(unsafe.Pointer(&bb)))
		if rgn != 0 {
			pDeleteObject.Call(rgn)
		}
		caption := uint32(0xFFFFFFFF) // DWMWA_COLOR_DEFAULT
		pDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&caption)), 4)
		if ws.Effect == "mica" {
			margins := [4]int32{-1, -1, -1, -1}
			pDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
			backdrop := uint32(2) // DWMSBT_MAINWINDOW : Mica
			hr, _, _ := pDwmSetWindowAttribute.Call(hwnd, 38, uintptr(unsafe.Pointer(&backdrop)), 4)
			logf("fenêtre transparente (mica) : flou %#x, fond %#x, Windows %d", uint32(hr1), uint32(hr), windowsBuild())
			return
		}
		// Verre : fond acrylique du système (ce qui est derrière la fenêtre,
		// flouté), par l'attribut documenté DWMWA_SYSTEMBACKDROP_TYPE.
		margins := [4]int32{-1, -1, -1, -1}
		pDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
		backdrop := uint32(3) // DWMSBT_TRANSIENTWINDOW : acrylique
		hr, _, _ := pDwmSetWindowAttribute.Call(hwnd, 38, uintptr(unsafe.Pointer(&backdrop)), 4)
		logf("fenêtre transparente (verre) : flou %#x, fond %#x, Windows %d", uint32(hr1), uint32(hr), windowsBuild())
		return
	}
	var rgb uint32
	if v, err := strconv.ParseUint(strings.TrimPrefix(ws.BG, "#"), 16, 32); err == nil && len(ws.BG) == 7 {
		rgb = uint32(v>>16&255) | uint32(v>>8&255)<<8 | uint32(v&255)<<16 // COLORREF 0x00BBGGRR
	} else if ws.Dark {
		rgb = 0x00202020
	} else {
		rgb = 0x00F3F3F3
	}
	pDwmSetWindowAttribute.Call(hwnd, 35, uintptr(unsafe.Pointer(&rgb)), 4) // DWMWA_CAPTION_COLOR
}

var pGetUserDefaultUILanguage = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// SystemLanguage : langue de l'interface de Windows.
func (p *winPlatform) SystemLanguage() string {
	r, _, _ := pGetUserDefaultUILanguage.Call()
	switch r & 0x3FF { // langue principale
	case 0x0C:
		return "fr"
	case 0x09:
		return "en"
	case 0x0A:
		return "es"
	case 0x07:
		return "de"
	case 0x10:
		return "it"
	case 0x16:
		return "pt"
	}
	return "en"
}
