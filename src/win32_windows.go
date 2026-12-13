//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	powrprof = syscall.NewLazyDLL("powrprof.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pPeekMessageW           = user32.NewProc("PeekMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pSendMessageW           = user32.NewProc("SendMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenuW            = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem     = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pGetCursorPos           = user32.NewProc("GetCursorPos")
	pLoadImageW             = user32.NewProc("LoadImageW")
	pLoadIconW              = user32.NewProc("LoadIconW")
	pGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	pRegisterHotKey         = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey       = user32.NewProc("UnregisterHotKey")
	pOpenClipboard          = user32.NewProc("OpenClipboard")
	pCloseClipboard         = user32.NewProc("CloseClipboard")
	pEmptyClipboard         = user32.NewProc("EmptyClipboard")
	pGetClipboardData       = user32.NewProc("GetClipboardData")
	pSetClipboardData       = user32.NewProc("SetClipboardData")
	pIsClipboardFormatAvail = user32.NewProc("IsClipboardFormatAvailable")
	pKeybdEvent             = user32.NewProc("keybd_event")
	pMapVirtualKeyW         = user32.NewProc("MapVirtualKeyW")
	pLockWorkStation        = user32.NewProc("LockWorkStation")
	pMessageBoxW            = user32.NewProc("MessageBoxW")
	pRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	pShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW          = shell32.NewProc("ShellExecuteW")
	pGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc            = kernel32.NewProc("GlobalAlloc")
	pGlobalFree             = kernel32.NewProc("GlobalFree")
	pGlobalLock             = kernel32.NewProc("GlobalLock")
	pGlobalUnlock           = kernel32.NewProc("GlobalUnlock")
	pGlobalSize             = kernel32.NewProc("GlobalSize")
	pRtlMoveMemory          = kernel32.NewProc("RtlMoveMemory")
	pSetSuspendState        = powrprof.NewProc("SetSuspendState")
	pPowerSetActiveOverlay  = powrprof.NewProc("PowerSetActiveOverlayScheme")
)

const (
	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmSysCommand    = 0x0112
	wmHotkey        = 0x0312
	wmNull          = 0x0000
	wmLButtonUp     = 0x0202
	wmLButtonDbl    = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	wmApp           = 0x8000
	wmTray          = wmApp + 1
	wmHotkeysReload = wmApp + 2
	wmShowNotif     = wmApp + 3

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10

	niifUser      = 0x4
	niifLargeIcon = 0x20

	mfString    = 0x0
	mfGrayed    = 0x1
	mfSeparator = 0x800
	mfPopup     = 0x10

	tpmReturnCmd   = 0x0100
	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080

	cfUnicodeText = 13
	gmemMoveable  = 0x2

	keyeventfExtended = 0x1
	keyeventfKeyUp    = 0x2

	scMonitorPower = 0xF170
	imageIcon      = 1
	smCxSmIcon     = 49
	smCySmIcon     = 50
	smCxIcon       = 11
	smCyIcon       = 12
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func utf16p(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func ptr(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }

func messageBox(title, text string, flags uintptr) {
	pMessageBoxW.Call(0, ptr(utf16p(text)), ptr(utf16p(title)), flags)
}
