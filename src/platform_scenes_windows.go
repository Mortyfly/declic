package main

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Place et état des fenêtres (annulation, scènes de bureau).

var (
	pGetWindowPlacement        = user32.NewProc("GetWindowPlacement")
	pSetWindowPlacement        = user32.NewProc("SetWindowPlacement")
	pGetApplicationUserModelID = kernel32.NewProc("GetApplicationUserModelId")
	pFindWindowExW             = user32.NewProc("FindWindowExW")
	pIsWindow                  = user32.NewProc("IsWindow")
)

type windowPlacement struct {
	Length, Flags, Show uint32
	Min, Max            point
	Normal              winRect
}

func (p *winPlatform) WindowStates() []WindowState {
	var out []WindowState
	for _, w := range p.Windows() {
		pl := windowPlacement{}
		pl.Length = uint32(unsafe.Sizeof(pl))
		if r, _, _ := pGetWindowPlacement.Call(w.Handle, uintptr(unsafe.Pointer(&pl))); r == 0 {
			continue
		}
		s := WindowState{Handle: w.Handle, Process: w.Process, Title: w.Title, Show: "normal"}
		r := pl.Normal
		switch pl.Show {
		case 2, 6, 7:
			s.Show = "min"
		case 3:
			s.Show = "max"
			// Agrandie : l'écran où elle est, pas celui d'où elle vient.
			pGetWindowRect.Call(w.Handle, uintptr(unsafe.Pointer(&r)))
		default:
			pGetWindowRect.Call(w.Handle, uintptr(unsafe.Pointer(&r)))
		}
		s.X, s.Y, s.W, s.H = int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top)
		if s.Target = windowAppID(w.Handle); s.Target != "" {
			s.Target = `shell:AppsFolder\` + s.Target
		} else {
			s.Target = windowProcessPath(w.Handle)
		}
		out = append(out, s)
	}
	return out
}

// windowAppID : l'identifiant d'une appli du Store ("" pour un programme classique).
func windowAppID(h uintptr) string {
	if strings.EqualFold(filepath.Base(windowProcessPath(h)), "ApplicationFrameHost.exe") {
		// Le cadre appartient à Windows ; l'appli est dans la fenêtre du dedans.
		if c, _, _ := pFindWindowExW.Call(h, 0, ptr(utf16p("Windows.UI.Core.CoreWindow")), 0); c != 0 {
			h = c
		} else {
			return ""
		}
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	hp, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid))
	if hp == 0 {
		return ""
	}
	defer pCloseHandle.Call(hp)
	buf := make([]uint16, 512)
	n := uint32(len(buf))
	if r, _, _ := pGetApplicationUserModelID.Call(hp, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func (p *winPlatform) SetWindowState(h uintptr, s WindowState) error {
	if r, _, _ := pIsWindow.Call(h); r == 0 {
		return errors.New(T("fenêtre fermée"))
	}
	if s.Show == "min" {
		pShowWindow.Call(h, 7) // SW_SHOWMINNOACTIVE
		return nil
	}
	x, y, w, hh := int32(s.X), int32(s.Y), int32(s.W), int32(s.H)
	r := winRect{x, y, x + w, y + hh}
	if mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 0); mon == 0 {
		// L'écran d'alors est débranché : la fenêtre vient sur l'écran principal.
		w, hh = min(w, metric(0)*9/10), min(hh, metric(1)*8/10)
		x, y = (metric(0)-w)/2, (metric(1)-hh)/2
	}
	pShowWindow.Call(h, 4) // SW_SHOWNOACTIVATE : ni réduite, ni agrandie, sans passer devant
	if s.Show == "max" {
		// Un peu plus petite, sur le bon écran, puis agrandie.
		pSetWindowPos.Call(h, 0, uintptr(x+w/8), uintptr(y+hh/8), uintptr(w*3/4), uintptr(hh*3/4), 0x4|0x10)
		pShowWindow.Call(h, 3)
		return nil
	}
	flags := uintptr(0x4 | 0x10) // NOZORDER | NOACTIVATE
	r1, _, _ := pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), flags)
	time.Sleep(10 * time.Millisecond)
	// Deux écrans d'échelles différentes : la taille se règle une fois arrivée.
	pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), flags)
	if r1 == 0 {
		return errors.New(T("cette fenêtre refuse d'être déplacée (lancée en administrateur ?)"))
	}
	return nil
}

var pMonitorFromRect = user32.NewProc("MonitorFromRect")

func (p *winPlatform) Wallpaper() string {
	buf := make([]uint16, 1024)
	if r, _, _ := pSystemParametersInfoW.Call(0x73, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), 0); r == 0 { // SPI_GETDESKWALLPAPER
		return ""
	}
	return syscall.UTF16ToString(buf)
}
