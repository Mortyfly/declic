//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	hwndValue   atomic.Uintptr
	trayApp     *App
	trayIconSm  uintptr
	trayIconLg  uintptr
	taskbarMsg  uintptr
	menuMu      sync.Mutex
	menuTargets = map[uintptr]string{} // identifiant de menu → raccourci
	hotkeyMu    sync.Mutex
	hotkeyIDs   = map[uintptr]string{} // identifiant de raccourci clavier → raccourci
	notifyQueue = make(chan [2]string, 32)
)

const paletteHotkeyID = 9000
const selectionHotkeyID = 9001

const (
	menuOpen        = 1
	menuQuit        = 2
	menuClip        = 3
	menuSort        = 4
	menuPalette     = 5
	menuCancelPower = 6
	menuStopRuns    = 8
	menuShare       = 7
	menuFirstS      = 100

	wmDeviceChange   = 0x0219
	dbtDeviceArrival = 0x8000
)

func trayHwnd() uintptr { return hwndValue.Load() }

func loadAppIcon(cx, cy uintptr) uintptr {
	hinst, _, _ := pGetModuleHandleW.Call(0)
	h, _, _ := pLoadImageW.Call(hinst, 1, imageIcon, cx, cy, 0)
	if h == 0 {
		h, _, _ = pLoadIconW.Call(0, 32512) // IDI_APPLICATION
	}
	return h
}

func trayData() notifyIconDataW {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = trayHwnd()
	nid.uID = 1
	return nid
}

func trayTip() string {
	tip := appName
	if trayApp != nil {
		st := trayApp.bridge.Status()
		if run, _ := st["running"].(bool); run {
			tip += " — pont téléphone actif"
		}
	}
	return tip
}

func addTrayIcon() {
	nid := trayData()
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTray
	nid.hIcon = trayIconSm
	copyUTF16(nid.szTip[:], trayTip())
	pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func removeTrayIcon() {
	nid := trayData()
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

// trayNotify peut être appelé depuis n'importe quel fil d'exécution.
func trayNotify(title, msg string) {
	select {
	case notifyQueue <- [2]string{title, msg}:
	default:
	}
	if h := trayHwnd(); h != 0 {
		pPostMessageW.Call(h, wmShowNotif, 0, 0)
	}
}

func flushNotifications() {
	for {
		select {
		case n := <-notifyQueue:
			nid := trayData()
			nid.uFlags = nifInfo | nifTip
			copyUTF16(nid.szTip[:], trayTip())
			copyUTF16(nid.szInfoTitle[:], n[0])
			copyUTF16(nid.szInfo[:], n[1])
			nid.dwInfoFlags = niifUser | niifLargeIcon
			nid.hBalloonIcon = trayIconLg
			pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
		default:
			return
		}
	}
}

func showMenu(hwnd uintptr) {
	m, _, _ := pCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer pDestroyMenu.Call(m)
	add := func(flags, id uintptr, text string) {
		pAppendMenuW.Call(m, flags, id, ptr(utf16p(text)))
	}
	if op, left := PendingPower(); op != "" {
		label := T("Annuler l'arrêt du PC")
		if op == "restart" {
			label = T("Annuler le redémarrage du PC")
		}
		add(mfString, menuCancelPower, fmt.Sprintf("%s (%d s)", label, int(left.Seconds()+0.5)))
		add(mfSeparator, 0, "")
	}
	if runs := trayApp.engine.Running(); len(runs) == 1 {
		add(mfString, menuStopRuns, fmt.Sprintf(T("Arrêter « %s »"), strings.ReplaceAll(runs[0].Name, "&", "&&")))
		add(mfSeparator, 0, "")
	} else if len(runs) > 1 {
		add(mfString, menuStopRuns, fmt.Sprintf(T("Arrêter les %d raccourcis en cours"), len(runs)))
		add(mfSeparator, 0, "")
	}
	add(mfString, menuOpen, T("Ouvrir Declic"))
	pSetMenuDefaultItem.Call(m, menuOpen, 0)
	if pk := trayApp.store.Config().PaletteHotkey(); pk != "" {
		add(mfString, menuPalette, T("Recherche")+"\t"+prettyHotkey(pk))
	} else {
		add(mfString, menuPalette, T("Recherche"))
	}
	if trayApp.store.Config().ClipOn() {
		add(mfString, menuClip, T("Historique du presse-papier"))
	}
	if trayApp.store.Config().ModuleOn("share") {
		add(mfString, menuShare, T("Partager des fichiers…"))
	}

	menuMu.Lock()
	menuTargets = map[uintptr]string{}
	id := uintptr(menuFirstS)
	var items []*Shortcut
	for _, sc := range trayApp.store.List() {
		if sc.InTray {
			items = append(items, sc)
		}
	}
	if len(items) > 0 {
		add(mfSeparator, 0, "")
		for _, sc := range items {
			if id > menuFirstS+40 {
				break
			}
			label := strings.ReplaceAll(sc.Name, "&", "&&")
			if sc.Hotkey != "" {
				label += "\t" + prettyHotkey(sc.Hotkey)
			}
			add(mfString, id, label)
			menuTargets[id] = sc.ID
			id++
		}
	}
	menuMu.Unlock()

	add(mfSeparator, 0, "")
	cfg := trayApp.store.Config()
	st := trayApp.bridge.Status()
	if run, _ := st["running"].(bool); run {
		ip := "?"
		if l := lanAddresses(); len(l) > 0 {
			ip = l[0]
		}
		add(mfString|mfGrayed, 0, fmt.Sprintf(T("Pont téléphone : %s:%d"), ip, cfg.BridgePort))
	} else {
		add(mfString|mfGrayed, 0, T("Pont téléphone : désactivé"))
	}
	add(mfSeparator, 0, "")
	add(mfString, menuQuit, T("Quitter Declic"))

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, tpmReturnCmd|tpmRightButton|tpmNoNotify, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	pPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case 0:
	case menuOpen:
		go plat.OpenEditorWindow(trayApp.editorURL())
	case menuPalette:
		go plat.ShowPalette(trayApp.editorURL() + "palette")
	case menuClip:
		go plat.OpenEditorWindow(trayApp.editorURL() + "#clipboard")
	case menuShare:
		go plat.OpenEditorWindow(trayApp.editorURL() + "#share")
	case menuCancelPower:
		if cancelPower() {
			plat.Notify(appName, T("Arrêt annulé."))
		}
	case menuStopRuns:
		trayApp.engine.StopRuns("", 0)
	case menuQuit:
		removeTrayIcon()
		logf("arrêt demandé depuis le menu")
		markStopped(dataDir())
		os.Exit(0)
	default:
		menuMu.Lock()
		target := menuTargets[cmd]
		menuMu.Unlock()
		if sc, ok := trayApp.store.Get(target); ok {
			go trayApp.engine.Run(sc, "", "menu")
		}
	}
}

func prettyHotkey(h string) string {
	parts := strings.Split(h, "+")
	for i, p := range parts {
		switch strings.ToLower(p) {
		case "ctrl", "control":
			parts[i] = "Ctrl"
		case "shift", "maj":
			parts[i] = "Maj"
		case "alt":
			parts[i] = "Alt"
		case "win":
			parts[i] = "Win"
		case "space":
			parts[i] = "Espace"
		default:
			parts[i] = strings.ToUpper(p)
		}
	}
	return strings.Join(parts, "+")
}

func registerHotkeys(hwnd uintptr) {
	hotkeyMu.Lock()
	defer hotkeyMu.Unlock()
	for id := range hotkeyIDs {
		pUnregisterHotKey.Call(hwnd, id)
	}
	hotkeyIDs = map[uintptr]string{}
	errs := map[string]string{}
	pUnregisterHotKey.Call(hwnd, paletteHotkeyID)
	if pk := trayApp.store.Config().PaletteHotkey(); pk != "" {
		if mods, vk, err := parseHotkey(pk); err != nil {
			errs["palette"] = err.Error()
		} else if r, _, _ := pRegisterHotKey.Call(hwnd, paletteHotkeyID, uintptr(mods), uintptr(vk)); r == 0 {
			errs["palette"] = "combinaison déjà utilisée par Windows ou une autre appli"
		}
	}
	pUnregisterHotKey.Call(hwnd, selectionHotkeyID)
	if sk := trayApp.store.Config().SelectionHotkey(); sk != "" {
		if mods, vk, err := parseHotkey(sk); err != nil {
			errs["selection"] = err.Error()
		} else if r, _, _ := pRegisterHotKey.Call(hwnd, selectionHotkeyID, uintptr(mods), uintptr(vk)); r == 0 {
			errs["selection"] = "combinaison déjà utilisée par Windows ou une autre appli"
		}
	}
	id := uintptr(1)
	for _, sc := range trayApp.store.List() {
		if strings.TrimSpace(sc.Hotkey) == "" {
			continue
		}
		mods, vk, err := parseHotkey(sc.Hotkey)
		if err != nil {
			errs[sc.ID] = err.Error()
			continue
		}
		if r, _, _ := pRegisterHotKey.Call(hwnd, id, uintptr(mods), uintptr(vk)); r == 0 {
			errs[sc.ID] = "combinaison déjà utilisée par Windows ou une autre appli"
			continue
		}
		hotkeyIDs[id] = sc.ID
		id++
	}
	if wp, ok := plat.(*winPlatform); ok {
		wp.mu.Lock()
		wp.hkErrors = errs
		wp.mu.Unlock()
	}
}

func wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if r, ok := shellMenuMsg(msg, wparam, lparam); ok {
		return r
	}
	switch msg {
	case wmShellMenu:
		handleShellMenu(hwnd)
		return 0
	case wmTray:
		switch lparam & 0xFFFF {
		case wmLButtonUp, wmLButtonDbl:
			go plat.OpenEditorWindow(trayApp.editorURL())
		case wmRButtonUp, wmContextMenu:
			showMenu(hwnd)
		}
		return 0
	case wmHotkey:
		if wparam == paletteHotkeyID {
			go plat.ShowPalette(trayApp.editorURL() + "palette")
			return 0
		}
		if wparam == selectionHotkeyID {
			go trayApp.selectionMenu()
			return 0
		}
		hotkeyMu.Lock()
		target := hotkeyIDs[wparam]
		hotkeyMu.Unlock()
		if sc, ok := trayApp.store.Get(target); ok {
			go trayApp.engine.Run(sc, "", "raccourci clavier")
		}
		return 0
	case wmHotkeysReload:
		registerHotkeys(hwnd)
		return 0
	case wmShowNotif:
		flushNotifications()
		return 0
	case wmDeviceChange:
		if wparam == dbtDeviceArrival {
			onDeviceArrival(lparam)
		}
		return 1
	case wmDestroy:
		logf("arrêt : fenêtre de Declic fermée par Windows")
		removeTrayIcon()
		pPostQuitMessage.Call(0)
		return 0
	}
	if taskbarMsg != 0 && msg == taskbarMsg {
		addTrayIcon() // l'Explorateur a redémarré : on remet l'icône
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func runApp(app *App) {
	runtime.LockOSThread()
	trayApp = app

	cxs, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	cys, _, _ := pGetSystemMetrics.Call(smCySmIcon)
	trayIconSm = loadAppIcon(cxs, cys)
	cxl, _, _ := pGetSystemMetrics.Call(smCxIcon)
	cyl, _, _ := pGetSystemMetrics.Call(smCyIcon)
	trayIconLg = loadAppIcon(cxl, cyl)
	go refreshShellIcon()

	hinst, _, _ := pGetModuleHandleW.Call(0)
	className := utf16p("DeclicTrayWindow")
	wc := wndClassExW{
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hinst,
		hIcon:         trayIconLg,
		hIconSm:       trayIconSm,
		lpszClassName: className,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		fatal(fmt.Sprintf("Impossible de créer la fenêtre système : %v", err))
	}
	hwnd, _, err := pCreateWindowExW.Call(0, ptr(className), ptr(utf16p(appName)), 0, 0, 0, 0, 0, 0, 0, hinst, 0)
	if hwnd == 0 {
		fatal(fmt.Sprintf("Impossible de créer la fenêtre système : %v", err))
	}
	hwndValue.Store(hwnd)
	taskbarMsg, _, _ = pRegisterWindowMessageW.Call(ptr(utf16p("TaskbarCreated")))

	addTrayIcon()
	registerHotkeys(hwnd)
	flushNotifications()
	if wp, ok := plat.(*winPlatform); ok {
		go wp.ensureAppShortcut()
	}

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	removeTrayIcon()
}
