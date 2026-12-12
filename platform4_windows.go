package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Ajouts 0.27 : sorties et micros par défaut, luminosité, mode d'affichage,
// placement des fenêtres, souris, frappe de texte, couleur d'un pixel.

var (
	dxva2                         = syscall.NewLazyDLL("dxva2.dll")
	pGetNumberOfPhysicalMonitors  = dxva2.NewProc("GetNumberOfPhysicalMonitorsFromHMONITOR")
	pGetPhysicalMonitors          = dxva2.NewProc("GetPhysicalMonitorsFromHMONITOR")
	pGetMonitorBrightness         = dxva2.NewProc("GetMonitorBrightness")
	pSetMonitorBrightness         = dxva2.NewProc("SetMonitorBrightness")
	pDestroyPhysicalMonitors      = dxva2.NewProc("DestroyPhysicalMonitors")
	pEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	pEnumDisplaySettingsW         = user32.NewProc("EnumDisplaySettingsW")
	pChangeDisplaySettingsExW     = user32.NewProc("ChangeDisplaySettingsExW")
	pMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	pGetWindowRect                = user32.NewProc("GetWindowRect")
	pDwmGetWindowAttribute        = dwmapi.NewProc("DwmGetWindowAttribute")
	pSetCursorPos                 = user32.NewProc("SetCursorPos")
	pMouseEvent                   = user32.NewProc("mouse_event")
	pGetPixel                     = gdi32.NewProc("GetPixel")
	pCreateFileW                  = kernel32.NewProc("CreateFileW")
	pDeviceIoControl              = kernel32.NewProc("DeviceIoControl")
	pPropVariantClear             = ole32.NewProc("PropVariantClear")
	clsidPolicyConfig             = parseGUID("{870AF99C-171D-4F9E-AF0D-E63DF40C2BC9}")
	iidIPolicyConfig              = parseGUID("{F8679F50-850A-41CF-9C72-430F290290C8}")
	pkeyDeviceFriendlyName        = propertyKey{parseGUID("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}
	ioctlVideoQueryBrightness     = uintptr(0x230498)
	ioctlVideoSetBrightness       = uintptr(0x23049C)
	ioctlVideoQuerySupportedLevel = uintptr(0x230494)
)

type propertyKey struct {
	Fmtid guid
	Pid   uint32
}

// ---------------------------------------------------------------------------
// Sorties audio et micros : liste, périphérique par défaut.

// withAudioEndpoints parcourt les périphériques audio actifs (sorties ou micros).
func withAudioEndpoints(capture bool, f func(en uintptr, list []AudioDevice) error) error {
	return onCOMThread(func() error {
		var en uintptr
		hr, _, _ := syscall.SyscallN(pCoCreateInstance.Addr(), uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, 23,
			uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en)))
		if hr != 0 || en == 0 {
			return fmt.Errorf(T("audio de Windows indisponible (0x%X)"), uint32(hr))
		}
		defer comRelease(en)
		flow := uintptr(0) // eRender
		if capture {
			flow = 1 // eCapture
		}
		devID := func(dev uintptr) string {
			var p uintptr
			if hr, _, _ := syscall.SyscallN(vtbl(dev, 5), dev, uintptr(unsafe.Pointer(&p))); hr != 0 || p == 0 { // GetId
				return ""
			}
			defer pCoTaskMemFree.Call(p)
			return utf16PtrToString(p, 512)
		}
		def := ""
		var d0 uintptr
		if hr, _, _ := syscall.SyscallN(vtbl(en, 4), en, flow, 1, uintptr(unsafe.Pointer(&d0))); hr == 0 && d0 != 0 { // GetDefaultAudioEndpoint(eMultimedia)
			def = devID(d0)
			comRelease(d0)
		}
		var coll uintptr
		if hr, _, _ := syscall.SyscallN(vtbl(en, 3), en, flow, 1, uintptr(unsafe.Pointer(&coll))); hr != 0 || coll == 0 { // EnumAudioEndpoints(DEVICE_STATE_ACTIVE)
			return fmt.Errorf(T("audio de Windows indisponible (0x%X)"), uint32(hr))
		}
		defer comRelease(coll)
		var n uint32
		syscall.SyscallN(vtbl(coll, 3), coll, uintptr(unsafe.Pointer(&n))) // GetCount
		var list []AudioDevice
		for i := uint32(0); i < n && i < 64; i++ {
			var dev uintptr
			if hr, _, _ := syscall.SyscallN(vtbl(coll, 4), coll, uintptr(i), uintptr(unsafe.Pointer(&dev))); hr != 0 || dev == 0 { // Item
				continue
			}
			d := AudioDevice{ID: devID(dev)}
			var store uintptr
			if hr, _, _ := syscall.SyscallN(vtbl(dev, 4), dev, 0, uintptr(unsafe.Pointer(&store))); hr == 0 && store != 0 { // OpenPropertyStore(STGM_READ)
				var pv [24]byte                                                                                                                                      // PROPVARIANT
				if hr, _, _ := syscall.SyscallN(vtbl(store, 5), store, uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&pv[0]))); hr == 0 { // GetValue
					if vt := *(*uint16)(unsafe.Pointer(&pv[0])); vt == 31 { // VT_LPWSTR
						d.Name = utf16PtrToString(*(*uintptr)(unsafe.Pointer(&pv[8])), 256)
					}
					pPropVariantClear.Call(uintptr(unsafe.Pointer(&pv[0])))
				}
				comRelease(store)
			}
			comRelease(dev)
			if d.ID == "" {
				continue
			}
			if d.Name == "" {
				d.Name = d.ID
			}
			d.Default = d.ID == def
			list = append(list, d)
		}
		sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
		return f(en, list)
	})
}

// utf16PtrToString lit une chaîne UTF-16 terminée par zéro (max caractères au plus).
func utf16PtrToString(p uintptr, max int) string {
	if p == 0 {
		return ""
	}
	u := make([]uint16, 0, 64)
	for i := 0; i < max; i++ {
		c := uint16(peek32(p+uintptr(i)*2) & 0xFFFF)
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return syscall.UTF16ToString(u)
}

func (p *winPlatform) AudioDevices(capture bool) ([]AudioDevice, error) {
	var out []AudioDevice
	err := withAudioEndpoints(capture, func(_ uintptr, list []AudioDevice) error {
		out = list
		return nil
	})
	return out, err
}

// SetAudioDevice : périphérique par défaut (son, multimédia et appels).
// name : une partie du nom, ou « next » pour passer au suivant.
func (p *winPlatform) SetAudioDevice(capture bool, name string) (string, error) {
	chosen := ""
	err := withAudioEndpoints(capture, func(_ uintptr, list []AudioDevice) error {
		d, err := pickAudioDevice(list, name)
		if err != nil {
			return err
		}
		var pc uintptr
		hr, _, _ := syscall.SyscallN(pCoCreateInstance.Addr(), uintptr(unsafe.Pointer(&clsidPolicyConfig)), 0, 23,
			uintptr(unsafe.Pointer(&iidIPolicyConfig)), uintptr(unsafe.Pointer(&pc)))
		if hr != 0 || pc == 0 {
			return fmt.Errorf(T("Windows refuse de changer le périphérique audio (0x%X)"), uint32(hr))
		}
		defer comRelease(pc)
		id := utf16p(d.ID)
		for role := uintptr(0); role < 3; role++ { // console, multimédia, communications
			if hr, _, _ := syscall.SyscallN(vtbl(pc, 13), pc, uintptr(unsafe.Pointer(id)), role); hr != 0 { // SetDefaultEndpoint
				return fmt.Errorf(T("Windows refuse de changer le périphérique audio (0x%X)"), uint32(hr))
			}
		}
		chosen = d.Name
		return nil
	})
	return chosen, err
}

// ---------------------------------------------------------------------------
// Luminosité : écran intégré (portable) et écrans externes (DDC/CI).

type physicalMonitor struct {
	Handle uintptr
	Desc   [128]uint16
}

var (
	monitorsMu   sync.Mutex
	monitorsList []uintptr
	monitorsCb   = syscall.NewCallback(func(hmon, hdc, rect, data uintptr) uintptr {
		monitorsList = append(monitorsList, hmon)
		return 1
	})
)

// displayMonitors : les écrans (HMONITOR), de gauche à droite.
func displayMonitors() []uintptr {
	monitorsMu.Lock()
	defer monitorsMu.Unlock()
	monitorsList = nil
	pEnumDisplayMonitors.Call(0, 0, monitorsCb, 0)
	out := monitorsList
	monitorsList = nil
	sort.SliceStable(out, func(i, j int) bool {
		var a, b monitorInfo
		a.Size, b.Size = uint32(unsafe.Sizeof(a)), uint32(unsafe.Sizeof(b))
		pGetMonitorInfoW.Call(out[i], uintptr(unsafe.Pointer(&a)))
		pGetMonitorInfoW.Call(out[j], uintptr(unsafe.Pointer(&b)))
		return a.Monitor[0] < b.Monitor[0]
	})
	return out
}

// eachPhysicalMonitor appelle f pour chaque écran externe pilotable.
func eachPhysicalMonitor(f func(h uintptr)) {
	if pGetPhysicalMonitors.Find() != nil {
		return
	}
	for _, hmon := range displayMonitors() {
		var n uint32
		if r, _, _ := pGetNumberOfPhysicalMonitors.Call(hmon, uintptr(unsafe.Pointer(&n))); r == 0 || n == 0 || n > 8 {
			continue
		}
		arr := make([]physicalMonitor, n)
		if r, _, _ := pGetPhysicalMonitors.Call(hmon, uintptr(n), uintptr(unsafe.Pointer(&arr[0]))); r == 0 {
			continue
		}
		for i := range arr {
			f(arr[i].Handle)
		}
		pDestroyPhysicalMonitors.Call(uintptr(n), uintptr(unsafe.Pointer(&arr[0])))
	}
}

// lcdBrightness lit ou règle l'écran intégré d'un portable (pilote \\.\LCD).
func lcdBrightness(set int) (int, bool) {
	h, _, _ := pCreateFileW.Call(uintptr(unsafe.Pointer(utf16p(`\\.\LCD`))), 0xC0000000, 3, 0, 3, 0, 0) // lecture/écriture, OPEN_EXISTING
	if h == 0 || h == ^uintptr(0) {
		return 0, false
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var got uint32
	var levels [256]byte
	r, _, _ := pDeviceIoControl.Call(h, ioctlVideoQuerySupportedLevel, 0, 0, uintptr(unsafe.Pointer(&levels[0])), 256, uintptr(unsafe.Pointer(&got)), 0)
	if r == 0 || got == 0 {
		return 0, false
	}
	supported := levels[:got]
	var cur [3]byte // DISPLAY_BRIGHTNESS : politique, secteur, batterie
	if set < 0 {
		if r, _, _ := pDeviceIoControl.Call(h, ioctlVideoQueryBrightness, 0, 0, uintptr(unsafe.Pointer(&cur[0])), 3, uintptr(unsafe.Pointer(&got)), 0); r == 0 {
			return 0, false
		}
		var st systemPowerStatus
		pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st)))
		if st.ACLineStatus == 0 {
			return int(cur[2]), true
		}
		return int(cur[1]), true
	}
	// Le niveau pris en charge le plus proche.
	best := supported[0]
	for _, l := range supported {
		if abs(int(l)-set) < abs(int(best)-set) {
			best = l
		}
	}
	cur = [3]byte{3, best, best} // DISPLAYPOLICY_BOTH
	if r, _, _ := pDeviceIoControl.Call(h, ioctlVideoSetBrightness, uintptr(unsafe.Pointer(&cur[0])), 3, 0, 0, uintptr(unsafe.Pointer(&got)), 0); r == 0 {
		return 0, false
	}
	return int(best), true
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (p *winPlatform) Brightness() (int, error) {
	if v, ok := lcdBrightness(-1); ok {
		return v, nil
	}
	level := -1
	eachPhysicalMonitor(func(h uintptr) {
		var lo, cur, hi uint32
		if r, _, _ := pGetMonitorBrightness.Call(h, uintptr(unsafe.Pointer(&lo)), uintptr(unsafe.Pointer(&cur)), uintptr(unsafe.Pointer(&hi))); r != 0 && hi > lo && level < 0 {
			level = int((cur - lo) * 100 / (hi - lo))
		}
	})
	if level < 0 {
		return 0, errors.New(T("luminosité non réglable sur cet écran (écran sans DDC/CI, ou option désactivée dans son menu)"))
	}
	return level, nil
}

func (p *winPlatform) SetBrightness(level int) error {
	level = max(0, min(100, level))
	done := false
	if _, ok := lcdBrightness(level); ok {
		done = true
	}
	eachPhysicalMonitor(func(h uintptr) {
		var lo, cur, hi uint32
		if r, _, _ := pGetMonitorBrightness.Call(h, uintptr(unsafe.Pointer(&lo)), uintptr(unsafe.Pointer(&cur)), uintptr(unsafe.Pointer(&hi))); r == 0 || hi <= lo {
			return
		}
		if r, _, _ := pSetMonitorBrightness.Call(h, uintptr(lo+(hi-lo)*uint32(level)/100)); r != 0 {
			done = true
		}
	})
	if !done {
		return errors.New(T("luminosité non réglable sur cet écran (écran sans DDC/CI, ou option désactivée dans son menu)"))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Mode d'affichage de l'écran principal : définition et fréquence.

type devMode struct {
	DeviceName                                        [32]uint16
	SpecVersion, DriverVersion, Size, DriverExtra     uint16
	Fields                                            uint32
	PosX, PosY                                        int32
	Orientation, FixedOutput                          uint32
	Color, Duplex, YResolution, TTOption, Collate     int16
	FormName                                          [32]uint16
	LogPixels                                         uint16
	BitsPerPel, PelsWidth, PelsHeight                 uint32
	DisplayFlags, DisplayFrequency                    uint32
	ICMMethod, ICMIntent, MediaType, DitherType       uint32
	Reserved1, Reserved2, PanningWidth, PanningHeight uint32
}

func (p *winPlatform) DisplayModes() ([]DisplayMode, DisplayMode, error) {
	var cur DisplayMode
	var dm devMode
	dm.Size = uint16(unsafe.Sizeof(dm))
	if r, _, _ := pEnumDisplaySettingsW.Call(0, ^uintptr(0), uintptr(unsafe.Pointer(&dm))); r == 0 { // ENUM_CURRENT_SETTINGS
		return nil, cur, errors.New(T("mode d'affichage illisible"))
	}
	cur = DisplayMode{W: int(dm.PelsWidth), H: int(dm.PelsHeight), Hz: int(dm.DisplayFrequency)}
	seen := map[DisplayMode]bool{}
	var out []DisplayMode
	for i := uintptr(0); i < 2000; i++ {
		var m devMode
		m.Size = uint16(unsafe.Sizeof(m))
		if r, _, _ := pEnumDisplaySettingsW.Call(0, i, uintptr(unsafe.Pointer(&m))); r == 0 {
			break
		}
		d := DisplayMode{W: int(m.PelsWidth), H: int(m.PelsHeight), Hz: int(m.DisplayFrequency)}
		if m.BitsPerPel < 24 || d.W < 800 || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.W*a.H != b.W*b.H {
			return a.W*a.H > b.W*b.H
		}
		return a.Hz > b.Hz
	})
	return out, cur, nil
}

func (p *winPlatform) SetDisplayMode(w, h, hz int) error {
	modes, cur, err := p.DisplayModes()
	if err != nil {
		return err
	}
	want, err := pickDisplayMode(modes, cur, w, h, hz)
	if err != nil {
		return err
	}
	if want == cur {
		return nil
	}
	var dm devMode
	dm.Size = uint16(unsafe.Sizeof(dm))
	dm.PelsWidth, dm.PelsHeight, dm.DisplayFrequency = uint32(want.W), uint32(want.H), uint32(want.Hz)
	dm.Fields = 0x80000 | 0x100000 | 0x400000                                                               // DM_PELSWIDTH | DM_PELSHEIGHT | DM_DISPLAYFREQUENCY
	if r, _, _ := pChangeDisplaySettingsExW.Call(0, uintptr(unsafe.Pointer(&dm)), 0, 2, 0); int32(r) != 0 { // CDS_TEST
		return fmt.Errorf(T("mode %d × %d à %d Hz refusé par l'écran"), want.W, want.H, want.Hz)
	}
	if r, _, _ := pChangeDisplaySettingsExW.Call(0, uintptr(unsafe.Pointer(&dm)), 0, 1, 0); int32(r) != 0 { // CDS_UPDATEREGISTRY
		return fmt.Errorf(T("mode %d × %d à %d Hz refusé par l'écran"), want.W, want.H, want.Hz)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Fenêtres : liste, placement (moitiés d'écran, centre, autre écran…).

var (
	winListMu sync.Mutex
	winList   []WindowInfo
	winListCb = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if vis, _, _ := pIsWindowVisible.Call(h); vis == 0 {
			return 1
		}
		title := windowText(h)
		if title == "" {
			return 1
		}
		ex, _, _ := pGetWindowLongPtrW.Call(h, uintptr(^uintptr(19))) // GWL_EXSTYLE
		cls := windowClass(h)
		if ex&0x80 != 0 || cls == "Shell_TrayWnd" || cls == "Progman" || cls == "WorkerW" { // WS_EX_TOOLWINDOW
			return 1
		}
		var cloaked uint32
		pDwmGetWindowAttribute.Call(h, 14, uintptr(unsafe.Pointer(&cloaked)), 4) // DWMWA_CLOAKED : appli du Store en arrière-plan
		if cloaked != 0 {
			return 1
		}
		if len(winList) < 200 {
			winList = append(winList, WindowInfo{Title: title, Process: filepath.Base(windowProcessPath(h)), Handle: h})
		}
		return 1
	})
)

func (p *winPlatform) Windows() []WindowInfo {
	winListMu.Lock()
	defer winListMu.Unlock()
	winList = nil
	pEnumWindows.Call(winListCb, 0)
	out := winList
	winList = nil
	return out
}

type winRect struct{ Left, Top, Right, Bottom int32 }

// frameInsets : la bordure invisible de Windows 10/11 autour d'une fenêtre
// (sans elle, deux moitiés d'écran laissent un espace entre elles).
func frameInsets(h uintptr) (l, t, r, b int32) {
	var outer, vis winRect
	pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&outer)))
	if hr, _, _ := pDwmGetWindowAttribute.Call(h, 9, uintptr(unsafe.Pointer(&vis)), unsafe.Sizeof(vis)); hr != 0 { // DWMWA_EXTENDED_FRAME_BOUNDS
		return 0, 0, 0, 0
	}
	return vis.Left - outer.Left, vis.Top - outer.Top, outer.Right - vis.Right, outer.Bottom - vis.Bottom
}

func (p *winPlatform) WindowPlace(process, op string, x, y, w, h int) error {
	var hw uintptr
	if name := normProc(process); name != "" {
		if l := visibleWindowsOf(name); len(l) > 0 {
			hw = l[0]
		} else {
			return fmt.Errorf(T("aucune fenêtre ouverte pour %s"), name)
		}
	} else if hw = targetWindow(); hw == 0 {
		return errors.New(T("aucune fenêtre active"))
	}
	switch op {
	case "maximize":
		pShowWindow.Call(hw, 3)
		return nil
	case "minimize":
		pShowWindow.Call(hw, 6)
		return nil
	case "restore":
		pShowWindow.Call(hw, 9)
		return nil
	}
	mon, _, _ := pMonitorFromWindow.Call(hw, 2) // MONITOR_DEFAULTTONEAREST
	var mi monitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return errors.New(T("écran introuvable"))
	}
	wa := mi.WorkArea
	if op == "next_monitor" {
		mons := displayMonitors()
		if len(mons) < 2 {
			return errors.New(T("un seul écran est branché"))
		}
		next := mons[0]
		for i, m := range mons {
			if m == mon {
				next = mons[(i+1)%len(mons)]
			}
		}
		var ni monitorInfo
		ni.Size = uint32(unsafe.Sizeof(ni))
		pGetMonitorInfoW.Call(next, uintptr(unsafe.Pointer(&ni)))
		zoomed, _, _ := pIsZoomed.Call(hw)
		pShowWindow.Call(hw, 9)
		var r winRect
		pGetWindowRect.Call(hw, uintptr(unsafe.Pointer(&r)))
		// Même place relative sur l'autre écran, taille ramenée à sa zone utile.
		ww, wh := min(r.Right-r.Left, ni.WorkArea[2]-ni.WorkArea[0]), min(r.Bottom-r.Top, ni.WorkArea[3]-ni.WorkArea[1])
		nx := ni.WorkArea[0] + (r.Left-wa[0])*(ni.WorkArea[2]-ni.WorkArea[0])/max(1, wa[2]-wa[0])
		ny := ni.WorkArea[1] + (r.Top-wa[1])*(ni.WorkArea[3]-ni.WorkArea[1])/max(1, wa[3]-wa[1])
		nx = max(ni.WorkArea[0], min(nx, ni.WorkArea[2]-ww))
		ny = max(ni.WorkArea[1], min(ny, ni.WorkArea[3]-wh))
		pSetWindowPos.Call(hw, 0, uintptr(nx), uintptr(ny), uintptr(ww), uintptr(wh), 0x4|0x10) // NOZORDER | NOACTIVATE
		if zoomed != 0 {
			pShowWindow.Call(hw, 3)
		}
		return nil
	}
	pShowWindow.Call(hw, 9) // une fenêtre agrandie ne se déplace pas : restaurée d'abord
	var cur winRect
	pGetWindowRect.Call(hw, uintptr(unsafe.Pointer(&cur)))
	il, it, ir, ib := frameInsets(hw)
	aw, ah := wa[2]-wa[0], wa[3]-wa[1]
	nx, ny, nw, nh := wa[0], wa[1], aw, ah
	switch op {
	case "left":
		nw = aw / 2
	case "right":
		nx, nw = wa[0]+aw/2, aw-aw/2
	case "top":
		nh = ah / 2
	case "bottom":
		ny, nh = wa[1]+ah/2, ah-ah/2
	case "top_left":
		nw, nh = aw/2, ah/2
	case "top_right":
		nx, nw, nh = wa[0]+aw/2, aw-aw/2, ah/2
	case "bottom_left":
		ny, nw, nh = wa[1]+ah/2, aw/2, ah-ah/2
	case "bottom_right":
		nx, ny, nw, nh = wa[0]+aw/2, wa[1]+ah/2, aw-aw/2, ah-ah/2
	case "center", "resize":
		nw, nh = cur.Right-cur.Left-il-ir, cur.Bottom-cur.Top-it-ib
		if w > 0 && h > 0 {
			nw, nh = int32(w), int32(h)
		} else if op == "resize" {
			return errors.New(T("taille à indiquer (ex. 1280x720)"))
		}
		nw, nh = min(nw, aw), min(nh, ah)
		nx, ny = wa[0]+(aw-nw)/2, wa[1]+(ah-nh)/2
	case "move":
		nw, nh = cur.Right-cur.Left-il-ir, cur.Bottom-cur.Top-it-ib
		if w > 0 && h > 0 {
			nw, nh = int32(w), int32(h)
		}
		nx, ny = wa[0]+int32(x), wa[1]+int32(y)
	default:
		return fmt.Errorf("action inconnue « %s »", op)
	}
	pSetWindowPos.Call(hw, 0, uintptr(nx-il), uintptr(ny-it), uintptr(nw+il+ir), uintptr(nh+it+ib), 0x4|0x10)
	return nil
}

// ActiveWindowRect : la fenêtre active, en coordonnées de la capture d'écran
// (origine : coin haut-gauche de l'ensemble des écrans).
func (p *winPlatform) ActiveWindowRect() (x, y, w, h int, ok bool) {
	hw := targetWindow()
	if hw == 0 {
		return 0, 0, 0, 0, false
	}
	var r winRect
	if hr, _, _ := pDwmGetWindowAttribute.Call(hw, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr != 0 {
		pGetWindowRect.Call(hw, uintptr(unsafe.Pointer(&r)))
	}
	ox, oy := metric(smXVirtualScreen), metric(smYVirtualScreen)
	return int(r.Left - ox), int(r.Top - oy), int(r.Right - r.Left), int(r.Bottom - r.Top), r.Right > r.Left && r.Bottom > r.Top
}

// ---------------------------------------------------------------------------
// Souris, frappe de texte, couleur d'un pixel.

func (p *winPlatform) Mouse(op string, x, y, n int) (string, error) {
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if op == "pos" {
		return fmt.Sprintf("%d,%d", pt.x, pt.y), nil
	}
	if x != mouseHere && y != mouseHere {
		pSetCursorPos.Call(uintptr(x), uintptr(y))
		time.Sleep(20 * time.Millisecond)
	}
	click := func(down, up uintptr) {
		pMouseEvent.Call(down, 0, 0, 0, 0)
		time.Sleep(15 * time.Millisecond)
		pMouseEvent.Call(up, 0, 0, 0, 0)
	}
	n = max(1, min(n, 50))
	switch op {
	case "move":
	case "click":
		for i := 0; i < n; i++ {
			click(0x2, 0x4)
			time.Sleep(40 * time.Millisecond)
		}
	case "double":
		click(0x2, 0x4)
		time.Sleep(60 * time.Millisecond)
		click(0x2, 0x4)
	case "right":
		click(0x8, 0x10)
	case "middle":
		click(0x20, 0x40)
	case "scroll_up", "scroll_down":
		delta := int32(120 * n)
		if op == "scroll_down" {
			delta = -delta
		}
		pMouseEvent.Call(0x800, 0, 0, uintptr(uint32(delta)), 0) // MOUSEEVENTF_WHEEL
	default:
		return "", fmt.Errorf("action inconnue « %s »", op)
	}
	return "", nil
}

// TypeText tape le texte touche par touche (pour les champs qui refusent le
// collage), dans la fenêtre active.
func (p *winPlatform) TypeText(text string, delayMs int) error {
	p.WaitKeysUp(800 * time.Millisecond)
	delay := time.Duration(max(0, min(delayMs, 500))) * time.Millisecond
	var batch []kbInput
	flush := func() {
		sendInputs(batch)
		batch = batch[:0]
	}
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch r {
		case '\n':
			batch = append(batch, vkInput(0x0D, false), vkInput(0x0D, true))
		case '\t':
			batch = append(batch, vkInput(0x09, false), vkInput(0x09, true))
		default:
			for _, u := range utf16Encode(r) {
				batch = append(batch, uniInput(u, false), uniInput(u, true))
			}
		}
		if delay > 0 || len(batch) >= 40 {
			flush()
			time.Sleep(delay)
		}
	}
	flush()
	return nil
}

func utf16Encode(r rune) []uint16 {
	if r < 0x10000 {
		return []uint16{uint16(r)}
	}
	r -= 0x10000
	return []uint16{uint16(0xD800 + (r>>10)&0x3FF), uint16(0xDC00 + r&0x3FF)}
}

// PixelColor : couleur « #RRGGBB » du point (x, y), ou sous la souris.
func (p *winPlatform) PixelColor(x, y int, cursor bool) (string, error) {
	if cursor {
		var pt point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		x, y = int(pt.x), int(pt.y)
	}
	dc, _, _ := pGetDC.Call(0)
	if dc == 0 {
		return "", errors.New(T("écran illisible"))
	}
	defer pReleaseDC.Call(0, dc)
	c, _, _ := pGetPixel.Call(dc, uintptr(x), uintptr(y))
	if uint32(c) == 0xFFFFFFFF {
		return "", errors.New(T("point hors de l'écran"))
	}
	return fmt.Sprintf("#%02X%02X%02X", c&0xFF, (c>>8)&0xFF, (c>>16)&0xFF), nil
}
