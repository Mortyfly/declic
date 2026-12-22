package main

import (
	"errors"
	"sync"
	"unsafe"
)

// Stylet simulé de Windows (10, version 1809 ou plus récent).

var (
	pCreateSyntheticPointerDevice  = user32.NewProc("CreateSyntheticPointerDevice")
	pInjectSyntheticPointerInput   = user32.NewProc("InjectSyntheticPointerInput")
	pDestroySyntheticPointerDevice = user32.NewProc("DestroySyntheticPointerDevice")
)

// penInfo : POINTER_TYPE_INFO avec un POINTER_PEN_INFO (152 octets).
type penInfo struct {
	Type uint32
	_    uint32
	// POINTER_INFO
	PointerType, PointerID, FrameID, Flags uint32
	Device, Hwnd                           uintptr
	Px, Hi, PxRaw, HiRaw                   point
	Time, History                          uint32
	InputData                              int32
	KeyStates                              uint32
	Perf                                   uint64
	Button                                 int32
	_                                      uint32
	// POINTER_PEN_INFO
	PenFlags, PenMask, Pressure, Rotation uint32
	TiltX, TiltY                          int32
	_                                     [24]byte
}

var penDev struct {
	mu   sync.Mutex
	h    uintptr
	down bool
}

func (p *winPlatform) PenInject(in PenInput) error {
	penDev.mu.Lock()
	defer penDev.mu.Unlock()
	if penDev.h == 0 {
		if pCreateSyntheticPointerDevice.Find() != nil {
			return errors.New(T("Le stylet demande Windows 10 (version 1809) ou plus récent."))
		}
		h, _, _ := pCreateSyntheticPointerDevice.Call(3, 1, 1) // PT_PEN, un seul, retour visuel de Windows
		if h == 0 {
			return errors.New(T("Windows a refusé le stylet."))
		}
		penDev.h, penDev.down = h, false
	}
	const inRange, inContact, down, update, up = 0x2, 0x4, 0x10000, 0x20000, 0x40000
	i := penInfo{Type: 3, PointerType: 3, PenMask: 1 | 4 | 8, Pressure: uint32(in.Pressure), TiltX: int32(in.TiltX), TiltY: int32(in.TiltY)}
	// Comptées depuis le coin du bureau entier : un écran à gauche du principal décale tout.
	i.Px = point{int32(in.X) - metric(76), int32(in.Y) - metric(77)} // SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN
	if in.Eraser {
		i.PenFlags = 2 | 4 // retourné, gomme
	}
	switch {
	case in.Touch && !penDev.down:
		i.Flags = inRange | inContact | down
	case in.Touch:
		i.Flags = inRange | inContact | update
	case penDev.down:
		i.Flags = up
		if in.Near {
			i.Flags |= inRange
		}
	case in.Near:
		i.Flags = inRange | update
	default:
		i.Flags = update
	}
	if ok, _, _ := pInjectSyntheticPointerInput.Call(penDev.h, uintptr(unsafe.Pointer(&i)), 1); ok == 0 {
		// Un stylet oublié par Windows (veille, bureau verrouillé) est refait au point suivant.
		pDestroySyntheticPointerDevice.Call(penDev.h)
		penDev.h, penDev.down = 0, false
		return errors.New(T("Windows a refusé le stylet."))
	}
	penDev.down = in.Touch
	return nil
}

func (p *winPlatform) PenClose() {
	penDev.mu.Lock()
	defer penDev.mu.Unlock()
	if penDev.h != 0 {
		pDestroySyntheticPointerDevice.Call(penDev.h)
		penDev.h, penDev.down = 0, false
	}
}

func (p *winPlatform) PenTarget(window bool) (PenArea, error) {
	h, _, _ := pGetForegroundWindow.Call()
	if window && h != 0 {
		switch windowClass(h) {
		case "Progman", "WorkerW", "Shell_TrayWnd": // le bureau : tout l'écran
		default:
			var r winRect
			// Le cadre visible, sans l'ombre (DWMWA_EXTENDED_FRAME_BOUNDS).
			if hr, _, _ := pDwmGetWindowAttribute.Call(h, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr != 0 {
				pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
			}
			if r.Right-r.Left > 40 && r.Bottom-r.Top > 40 {
				return PenArea{int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top), windowText(h)}, nil
			}
		}
	}
	var mon uintptr
	if h != 0 {
		mon, _, _ = pMonitorFromWindow.Call(h, 2)
	} else {
		mon, _, _ = pMonitorFromPoint.Call(0, 1)
	}
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return PenArea{}, errors.New(T("aucun écran trouvé"))
	}
	m := mi.Monitor
	return PenArea{X: int(m[0]), Y: int(m[1]), W: int(m[2] - m[0]), H: int(m[3] - m[1])}, nil
}
