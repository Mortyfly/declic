package main

import (
	"path/filepath"
	"unsafe"
)

func (p *winPlatform) Pointer(ev PointerEvent) error {
	if ev.DX != 0 || ev.DY != 0 {
		pMouseEvent.Call(0x1, uintptr(uint32(int32(ev.DX))), uintptr(uint32(int32(ev.DY))), 0, 0) // MOUSEEVENTF_MOVE
	}
	if ev.Wheel != 0 {
		pMouseEvent.Call(0x800, 0, 0, uintptr(uint32(int32(ev.Wheel))), 0)
	}
	if ev.HWheel != 0 {
		pMouseEvent.Call(0x1000, 0, 0, uintptr(uint32(int32(ev.HWheel))), 0)
	}
	switch ev.Op {
	case "down":
		pMouseEvent.Call(0x2, 0, 0, 0, 0)
	case "up":
		pMouseEvent.Call(0x4, 0, 0, 0, 0)
	case "click", "right", "middle", "double":
		_, err := p.Mouse(ev.Op, mouseHere, mouseHere, 1)
		return err
	}
	return nil
}

func (p *winPlatform) FullscreenApp() (f FullscreenInfo) {
	h, _, _ := pGetForegroundWindow.Call()
	if h == 0 {
		return
	}
	switch windowClass(h) {
	case "Progman", "WorkerW", "Shell_TrayWnd":
		return
	}
	if z, _, _ := pIsZoomed.Call(h); z != 0 { // agrandie, pas en plein écran
		return
	}
	mon, _, _ := pMonitorFromWindow.Call(h, 2)
	var mi monitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	var r winRect
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	if r.Left > mi.Monitor[0] || r.Top > mi.Monitor[1] || r.Right < mi.Monitor[2] || r.Bottom < mi.Monitor[3] {
		return
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	f.Process, f.Title = filepath.Base(windowProcessPath(h)), windowText(h)
	if ns := processBorn(pid); ns > 0 {
		f.Since = ns / 1e6
	}
	return
}
