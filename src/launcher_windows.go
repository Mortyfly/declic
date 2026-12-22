//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Mini-lanceur, côté Windows : applis installées, icônes, menu clic droit de
// l'Explorateur (le vrai, avec « Ouvrir avec », « Envoyer vers », 7-Zip…
// et les raccourcis Declic du clic droit).

var (
	pSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	pSHParseDisplayName          = shell32.NewProc("SHParseDisplayName")
	pSHBindToParent              = shell32.NewProc("SHBindToParent")
	pCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	pCoUninitialize              = ole32.NewProc("CoUninitialize")
	pOleInitialize               = ole32.NewProc("OleInitialize")
	pGetObjectW                  = gdi32.NewProc("GetObjectW")
	pClientToScreen              = user32.NewProc("ClientToScreen")
)

var (
	iidShellItemImageFactory = parseGUID("{BCC18B79-BA16-442F-80C4-8A59C30C463B}")
	iidShellFolder           = parseGUID("{000214E6-0000-0000-C000-000000000046}")
	iidContextMenu           = parseGUID("{000214E4-0000-0000-C000-000000000046}")
	iidContextMenu2          = parseGUID("{000214F4-0000-0000-C000-000000000046}")
	iidContextMenu3          = parseGUID("{BCFCE0A0-EC17-11D0-8D10-00A0C90F2719}")
)

// comCall appelle la méthode n° i de l'objet COM obj. Les adresses données en
// arguments restent valables pendant l'appel (sans la directive, Go peut
// déplacer la pile et Windows écrirait à côté).
//
//go:uintptrescapes
func comCall(obj uintptr, i int, args ...uintptr) uintptr {
	// obj pointe vers un objet dont le premier mot est la table des méthodes.
	vtbl := **(***[1 << 10]uintptr)(unsafe.Pointer(&obj))
	fn := vtbl[i]
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func comQI(obj uintptr, iid *guid) uintptr {
	var out uintptr
	if comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))) != 0 {
		return 0
	}
	return out
}

// ---------------------------------------------------------------------------
// Applis : raccourcis du menu Démarrer, puis applis du Store (Get-StartApps).

func startMenuDirs() []string {
	var out []string
	if d := os.Getenv("ProgramData"); d != "" {
		out = append(out, filepath.Join(d, `Microsoft\Windows\Start Menu\Programs`))
	}
	if d := os.Getenv("APPDATA"); d != "" {
		out = append(out, filepath.Join(d, `Microsoft\Windows\Start Menu\Programs`))
	}
	return out
}

var (
	appsCacheMu sync.Mutex
	storeApps   []AppEntry
	storeAppsAt time.Time
)

func (p *winPlatform) Apps() []AppEntry {
	seen := map[string]bool{}
	var out []AppEntry
	for _, dir := range startMenuDirs() {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".lnk" && ext != ".url" && ext != ".appref-ms" {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			key := strings.ToLower(name)
			if seen[key] || strings.EqualFold(name, "desktop") {
				return nil
			}
			seen[key] = true
			a := AppEntry{Name: name, Target: path}
			if ext == ".lnk" {
				t, icon := lnkInfo(path)
				if t = expandWinEnv(t); t != "" {
					a.Exe = t
				}
				if strings.EqualFold(filepath.Ext(icon), ".ico") || strings.EqualFold(filepath.Ext(icon), ".exe") {
					a.Icon = icon
				}
			}
			out = append(out, a)
			return nil
		})
	}
	for _, a := range p.storeApps() {
		if !seen[strings.ToLower(a.Name)] {
			seen[strings.ToLower(a.Name)] = true
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// storeApps : Get-StartApps (lent : une fois par heure au plus).
func (p *winPlatform) storeApps() []AppEntry {
	if !launcherOpened.Load() && time.Since(startTime) < 10*time.Minute {
		return nil // voir launcherOpened
	}
	appsCacheMu.Lock()
	if time.Since(storeAppsAt) < time.Hour && storeApps != nil {
		out := storeApps
		appsCacheMu.Unlock()
		return out
	}
	appsCacheMu.Unlock()
	raw, err := p.runPS("Get-StartApps | Select-Object Name, AppID | ConvertTo-Json -Compress", 40*time.Second)
	if err != nil {
		logf("lanceur : liste des applis du Store impossible (%v)", err)
		return nil
	}
	var list []struct{ Name, AppID string }
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{") {
		raw = "[" + raw + "]"
	}
	if json.Unmarshal([]byte(raw), &list) != nil {
		return nil
	}
	var out []AppEntry
	for _, a := range list {
		if a.Name == "" || a.AppID == "" {
			continue
		}
		e := AppEntry{Name: a.Name, Target: `shell:AppsFolder\` + a.AppID, Store: strings.Contains(a.AppID, "!")}
		if !e.Store && (strings.Contains(a.AppID, `\`) || strings.Contains(a.AppID, ":")) {
			// Programme classique connu par son chemin (« {dossier}\appli.exe ») : on ne sait
			// pas toujours le retrouver, le menu Démarrer l'a souvent déjà.
			e.Exe = ""
		}
		out = append(out, e)
	}
	appsCacheMu.Lock()
	storeApps, storeAppsAt = out, time.Now()
	appsCacheMu.Unlock()
	return out
}

func (p *winPlatform) ShellVerb(verb, target string) error {
	if verb == "openas" {
		return openWithDialog(target)
	}
	return shellExecute(verb, target, "")
}

// ---------------------------------------------------------------------------
// Icônes : IShellItemImageFactory (fichiers, dossiers, applis du Store).

type bitmapObj struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            uintptr
}

func (p *winPlatform) IconPNG(target string, size int) ([]byte, error) {
	b, w, err := shellItemIcon(target, size)
	if err == nil && w >= 8 {
		return b, nil
	}
	// Repli : l'icône classique du fichier (SHGetFileInfo).
	if b2, err2 := fileInfoIcon(target); err2 == nil {
		return b2, nil
	}
	if err == nil {
		return b, nil
	}
	return nil, err
}

type shFileInfoW struct {
	Icon        uintptr
	IconIndex   int32
	Attributes  uint32
	DisplayName [260]uint16
	TypeName    [80]uint16
}

type iconInfo struct {
	IsIcon      int32
	XHot, YHot  uint32
	Mask, Color uintptr
}

var (
	pSHGetFileInfoW = shell32.NewProc("SHGetFileInfoW")
	pGetIconInfo    = user32.NewProc("GetIconInfo")
	pDestroyIcon    = user32.NewProc("DestroyIcon")
)

func fileInfoIcon(target string) ([]byte, error) {
	var sfi shFileInfoW
	// SHGFI_ICON | SHGFI_LARGEICON
	if r, _, _ := pSHGetFileInfoW.Call(ptr(utf16p(target)), 0, uintptr(unsafe.Pointer(&sfi)), unsafe.Sizeof(sfi), 0x100); r == 0 || sfi.Icon == 0 {
		return nil, errors.New("icône introuvable")
	}
	defer pDestroyIcon.Call(sfi.Icon)
	var ii iconInfo
	if r, _, _ := pGetIconInfo.Call(sfi.Icon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, errors.New("icône illisible")
	}
	defer pDeleteObject.Call(ii.Mask)
	if ii.Color == 0 {
		return nil, errors.New("icône monochrome")
	}
	defer pDeleteObject.Call(ii.Color)
	b, _, err := hbitmapPNG(ii.Color)
	return b, err
}

func shellItemIcon(target string, size int) ([]byte, int, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, 2); r == 0 || r == 1 { // S_OK, S_FALSE
		defer pCoUninitialize.Call()
	}
	var fac uintptr
	hr, _, _ := pSHCreateItemFromParsingName.Call(ptr(utf16p(target)), 0, uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&fac)))
	if hr != 0 || fac == 0 {
		return nil, 0, fmt.Errorf("icône introuvable (0x%X)", uint32(hr))
	}
	defer comRelease(fac)
	var hbm uintptr
	sz := uintptr(uint32(size)) | uintptr(uint32(size))<<32
	// SIIGBF_ICONONLY : l'icône, pas la miniature (plus rapide)
	if hr := comCall(fac, 3, sz, 0x4, uintptr(unsafe.Pointer(&hbm))); hr != 0 || hbm == 0 {
		return nil, 0, fmt.Errorf("icône indisponible (0x%X)", uint32(hr))
	}
	defer pDeleteObject.Call(hbm)
	return hbitmapPNG(hbm)
}

func hbitmapPNG(hbm uintptr) ([]byte, int, error) {
	var bm bitmapObj
	if r, _, _ := pGetObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, 0, errors.New("image illisible")
	}
	w, h := int(bm.Width), int(bm.Height)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil, 0, errors.New("taille d'icône inattendue")
	}
	bi := bitmapInfoHeader{Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	buf := make([]byte, w*h*4)
	dc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, dc)
	if r, _, _ := pGetDIBits.Call(dc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0); r == 0 {
		return nil, 0, errors.New("image illisible")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasAlpha := false
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0 {
			hasAlpha = true
			break
		}
	}
	for i := 0; i < w*h; i++ {
		b, g, r, a := buf[i*4], buf[i*4+1], buf[i*4+2], buf[i*4+3]
		if !hasAlpha {
			a = 255
		} else if a > 0 && a < 255 { // alpha prémultiplié → normal
			r, g, b = byte(int(r)*255/int(a)), byte(int(g)*255/int(a)), byte(int(b)*255/int(a))
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, 0, err
	}
	return out.Bytes(), w, nil
}

// ---------------------------------------------------------------------------
// Menu clic droit de l'Explorateur, affiché depuis la fenêtre système de
// Declic (son fil a la boucle de messages qui fait vivre les sous-menus).

type shellMenuReq struct {
	target string
	x, y   int
	done   chan shellMenuRes
}

type shellMenuRes struct {
	ok  bool
	err error
}

const wmShellMenu = wmApp + 20

var (
	shellMenuQueue = make(chan shellMenuReq, 1)
	curMenu2       uintptr // IContextMenu2/3 du menu affiché (sous-menus dynamiques)
	curMenu3       uintptr
	oleOnce        sync.Once
)

func (p *winPlatform) ShellMenu(target string, x, y int) (bool, error) {
	h := trayHwnd()
	if h == 0 {
		return false, errors.New("fenêtre système indisponible")
	}
	req := shellMenuReq{target: target, x: x, y: y, done: make(chan shellMenuRes, 1)}
	select {
	case shellMenuQueue <- req:
	default:
		return false, errors.New("un menu est déjà ouvert")
	}
	pPostMessageW.Call(h, wmShellMenu, 0, 0)
	select {
	case r := <-req.done:
		if !r.ok {
			// Menu fermé sans choix : le lanceur reprend la main.
			if h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(paletteTitle))); h != 0 {
				focusWindow(h)
			}
		}
		return r.ok, r.err
	case <-time.After(10 * time.Minute):
		return false, errors.New("menu sans réponse")
	}
}

type cmInvoke struct {
	Size, Mask                                uint32
	Hwnd, Verb, Params, Dir                   uintptr
	Show                                      int32
	HotKey                                    uint32
	Icon, Title, VerbW, ParamsW, DirW, TitleW uintptr
	PtX, PtY                                  int32
}

// menuPoint : position à l'écran. (x, y) sont relatifs à la zone du lanceur.
func menuPoint(x, y int) point {
	pt := point{int32(x), int32(y)}
	if h, _, _ := pFindWindowW.Call(ptr(utf16p("webview")), ptr(utf16p(paletteTitle))); h != 0 && (x != 0 || y != 0) {
		pClientToScreen.Call(h, uintptr(unsafe.Pointer(&pt)))
		return pt
	}
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt
}

// handleShellMenu tourne dans le fil de la fenêtre système.
func handleShellMenu(hwnd uintptr) {
	var req shellMenuReq
	select {
	case req = <-shellMenuQueue:
	default:
		return
	}
	ok, err := showShellMenu(hwnd, req)
	req.done <- shellMenuRes{ok, err}
}

func showShellMenu(hwnd uintptr, req shellMenuReq) (bool, error) {
	oleOnce.Do(func() { pOleInitialize.Call(0) })
	var pidl uintptr
	if hr, _, _ := pSHParseDisplayName.Call(ptr(utf16p(req.target)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0); hr != 0 || pidl == 0 {
		return false, fmt.Errorf("élément introuvable (0x%X)", uint32(hr))
	}
	defer pCoTaskMemFree.Call(pidl)
	var folder, child uintptr
	if hr, _, _ := pSHBindToParent.Call(pidl, uintptr(unsafe.Pointer(&iidShellFolder)), uintptr(unsafe.Pointer(&folder)), uintptr(unsafe.Pointer(&child))); hr != 0 || folder == 0 {
		return false, fmt.Errorf("dossier introuvable (0x%X)", uint32(hr))
	}
	defer comRelease(folder)
	var cm uintptr
	// IShellFolder::GetUIObjectOf
	if hr := comCall(folder, 10, hwnd, 1, uintptr(unsafe.Pointer(&child)), uintptr(unsafe.Pointer(&iidContextMenu)), 0, uintptr(unsafe.Pointer(&cm))); hr != 0 || cm == 0 {
		return false, fmt.Errorf("menu indisponible (0x%X)", uint32(hr))
	}
	defer comRelease(cm)
	cm3, cm2 := comQI(cm, &iidContextMenu3), comQI(cm, &iidContextMenu2)
	defer comRelease(cm3)
	defer comRelease(cm2)
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return false, errors.New("menu impossible")
	}
	defer pDestroyMenu.Call(menu)
	flags := uintptr(0)
	if keyDown(0x10) { // Maj : les commandes étendues, comme dans l'Explorateur
		flags |= 0x100
	}
	// IContextMenu::QueryContextMenu
	if hr := comCall(cm, 3, menu, 0, 1, 0x7FFF, flags); int32(hr) < 0 {
		return false, fmt.Errorf("menu impossible (0x%X)", uint32(hr))
	}
	pt := menuPoint(req.x, req.y)
	curMenu2, curMenu3 = cm2, cm3
	pSetForegroundWindow.Call(hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	curMenu2, curMenu3 = 0, 0
	pPostMessageW.Call(hwnd, wmNull, 0, 0)
	if cmd == 0 {
		return false, nil
	}
	ci := cmInvoke{Mask: 0x4000 | 0x20000000, Hwnd: hwnd, Verb: cmd - 1, VerbW: cmd - 1, Show: 1, PtX: pt.x, PtY: pt.y} // CMIC_MASK_UNICODE | CMIC_MASK_PTINVOKE
	ci.Size = uint32(unsafe.Sizeof(ci))
	if dir := filepath.Dir(req.target); !strings.HasPrefix(req.target, "shell:") {
		ci.DirW = ptr(utf16p(dir))
	}
	if hr := comCall(cm, 4, uintptr(unsafe.Pointer(&ci))); int32(hr) < 0 && uint32(hr) != 0x800704C7 { // annulé par l'utilisateur
		return true, fmt.Errorf("commande impossible (0x%X)", uint32(hr))
	}
	return true, nil
}

// shellMenuMsg : messages des sous-menus dynamiques (« Ouvrir avec », « Envoyer vers »…).
func shellMenuMsg(msg, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case 0x0117, 0x002B, 0x002C, 0x0120: // WM_INITMENUPOPUP, WM_DRAWITEM, WM_MEASUREITEM, WM_MENUCHAR
	default:
		return 0, false
	}
	if curMenu3 != 0 {
		var res uintptr
		if comCall(curMenu3, 7, msg, wparam, lparam, uintptr(unsafe.Pointer(&res))) == 0 {
			return res, true
		}
	}
	if curMenu2 != 0 && msg != 0x0120 {
		if comCall(curMenu2, 6, msg, wparam, lparam) == 0 {
			return 0, true
		}
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Disques

var (
	pGetLogicalDrives      = kernel32.NewProc("GetLogicalDrives")
	pGetDriveTypeW         = kernel32.NewProc("GetDriveTypeW")
	pGetVolumeInformationW = kernel32.NewProc("GetVolumeInformationW")
	pSetErrorMode          = kernel32.NewProc("SetErrorMode")
)

func (p *winPlatform) Drives() []DriveInfo {
	// Pas de fenêtre « insérez un disque » pour un lecteur vide.
	old, _, _ := pSetErrorMode.Call(0x0001)
	defer pSetErrorMode.Call(old)
	mask, _, _ := pGetLogicalDrives.Call()
	var out []DriveInfo
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		kind := map[uintptr]string{2: "removable", 3: "fixed", 4: "network", 6: "fixed"}
		t, _, _ := pGetDriveTypeW.Call(ptr(utf16p(root)))
		k, ok := kind[t]
		if !ok {
			continue // lecteur CD, inconnu
		}
		var label [261]uint16
		if r, _, _ := pGetVolumeInformationW.Call(ptr(utf16p(root)), uintptr(unsafe.Pointer(&label[0])), 261, 0, 0, 0, 0, 0); r == 0 {
			continue // pas de média
		}
		var total uint64
		pGetDiskFreeSpaceExW.Call(ptr(utf16p(root)), 0, uintptr(unsafe.Pointer(&total)), 0)
		out = append(out, DriveInfo{Root: root, Label: syscall.UTF16ToString(label[:]), Kind: k, GB: float64(total) / 1e9})
	}
	return out
}

// ---------------------------------------------------------------------------
// « Ouvrir avec… » : la fenêtre de Windows qui propose les applis.

var pSHOpenWithDialog = shell32.NewProc("SHOpenWithDialog")

type openAsInfo struct {
	File, Class *uint16
	Flags       uint32
}

func openWithDialog(target string) error {
	if pSHOpenWithDialog.Find() != nil {
		return openAsRunDLL(target)
	}
	go func() { // fenêtre modale : son propre fil, sans bloquer la réponse
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if r, _, _ := pCoInitializeEx.Call(0, 2); r == 0 || r == 1 {
			defer pCoUninitialize.Call()
		}
		info := openAsInfo{File: utf16p(target), Flags: 0x1 | 0x2 | 0x4} // ALLOW_REGISTRATION | REGISTER_EXT | EXEC
		hr, _, _ := pSHOpenWithDialog.Call(0, uintptr(unsafe.Pointer(&info)))
		runtime.KeepAlive(info.File)
		// 0x800704C7 : fenêtre fermée sans choisir d'appli.
		if hr != 0 && uint32(hr) != 0x800704C7 {
			logf("ouvrir avec : SHOpenWithDialog 0x%X, repli", uint32(hr))
			_ = openAsRunDLL(target)
		}
	}()
	return nil
}

// Ancienne méthode : le chemin doit arriver tel quel, sans guillemets
// (exec les ajoutait dès qu'il y a une espace, et rien ne s'ouvrait).
func openAsRunDLL(target string) error {
	cmd := exec.Command("rundll32.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "rundll32.exe shell32.dll,OpenAs_RunDLL " + target}
	return cmd.Start()
}
