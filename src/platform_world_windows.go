package main

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Notifications affichées par Windows (UserNotificationListener).

var iidToastListenerStatics = parseGUID("{FF6123CF-4386-4AA3-B73D-B804E5B63B23}")

func rtGet(obj uintptr, i int) uintptr {
	var out uintptr
	if r, _, _ := syscall.SyscallN(vtbl(obj, i), obj, uintptr(unsafe.Pointer(&out))); r != 0 {
		return 0
	}
	return out
}

func rtString(obj uintptr, i int) string {
	hs := rtGet(obj, i)
	if hs == 0 {
		return ""
	}
	defer pWindowsDeleteString.Call(hs)
	return hstring(hs)
}

func rtStatics(name string, iid unsafe.Pointer) (uintptr, error) {
	if pRoGetActivationFactory.Find() != nil {
		return 0, errors.New("WinRT absent")
	}
	u := syscall.StringToUTF16(name)
	var hs, out uintptr
	if r, _, _ := syscall.SyscallN(pWindowsCreateString.Addr(), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&hs))); r != 0 {
		return 0, errors.New("HSTRING")
	}
	defer pWindowsDeleteString.Call(hs)
	if r, _, _ := syscall.SyscallN(pRoGetActivationFactory.Addr(), hs, uintptr(iid), uintptr(unsafe.Pointer(&out))); r != 0 || out == 0 {
		return 0, fmt.Errorf("fabrique 0x%X", uint32(r))
	}
	return out, nil
}

func (p *winPlatform) Notifications() ([]ToastInfo, error) {
	var out []ToastInfo
	err := onCOMThread(func() error {
		st, err := rtStatics("Windows.UI.Notifications.Management.UserNotificationListener", unsafe.Pointer(&iidToastListenerStatics))
		if err != nil {
			return err
		}
		defer comRelease(st)
		l := rtGet(st, 6) // Current
		if l == 0 {
			return errors.New(T("Windows ne donne pas accès aux notifications"))
		}
		defer comRelease(l)
		var access int32
		syscall.SyscallN(vtbl(l, 7), l, uintptr(unsafe.Pointer(&access))) // GetAccessStatus
		if access != 1 {
			return errors.New(T("accès aux notifications refusé (Paramètres Windows › Confidentialité › Notifications)"))
		}
		var op uintptr
		if r, _, _ := syscall.SyscallN(vtbl(l, 10), l, 1, uintptr(unsafe.Pointer(&op))); r != 0 || op == 0 { // GetNotificationsAsync(Toast)
			return fmt.Errorf("GetNotificationsAsync 0x%X", uint32(r))
		}
		defer comRelease(op)
		if err := awaitAsync(op); err != nil {
			return err
		}
		list := rtGet(op, 8) // GetResults
		if list == 0 {
			return nil
		}
		defer comRelease(list)
		var n uint32
		syscall.SyscallN(vtbl(list, 7), list, uintptr(unsafe.Pointer(&n)))
		for i := uint32(0); i < n && i < 100; i++ {
			var un uintptr
			if r, _, _ := syscall.SyscallN(vtbl(list, 6), list, uintptr(i), uintptr(unsafe.Pointer(&un))); r != 0 || un == 0 {
				continue
			}
			out = append(out, readToast(un))
			comRelease(un)
		}
		return nil
	})
	return out, err
}

func readToast(un uintptr) (t ToastInfo) {
	syscall.SyscallN(vtbl(un, 8), un, uintptr(unsafe.Pointer(&t.ID)))
	if app := rtGet(un, 7); app != 0 {
		t.AppID = rtString(app, 7)
		if d := rtGet(app, 8); d != 0 {
			t.App = rtString(d, 6)
			comRelease(d)
		}
		comRelease(app)
	}
	if t.App == "" {
		t.App = t.AppID
	}
	notif := rtGet(un, 6)
	if notif == 0 {
		return
	}
	defer comRelease(notif)
	vis := rtGet(notif, 8)
	if vis == 0 {
		return
	}
	defer comRelease(vis)
	binds := rtGet(vis, 8)
	if binds == 0 {
		return
	}
	defer comRelease(binds)
	var b uintptr
	if r, _, _ := syscall.SyscallN(vtbl(binds, 6), binds, 0, uintptr(unsafe.Pointer(&b))); r != 0 || b == 0 {
		return
	}
	defer comRelease(b)
	texts := rtGet(b, 11) // GetTextElements
	if texts == 0 {
		return
	}
	defer comRelease(texts)
	var n uint32
	syscall.SyscallN(vtbl(texts, 7), texts, uintptr(unsafe.Pointer(&n)))
	for i := uint32(0); i < n && i < 10; i++ {
		var e uintptr
		if r, _, _ := syscall.SyscallN(vtbl(texts, 6), texts, uintptr(i), uintptr(unsafe.Pointer(&e))); r != 0 || e == 0 {
			continue
		}
		s := rtString(e, 6)
		comRelease(e)
		if i == 0 {
			t.Title = s
		} else if t.Text == "" {
			t.Text = s
		} else {
			t.Text += "\n" + s
		}
	}
	return
}

// ---------------------------------------------------------------------------
// Manette (XInput : Xbox et compatibles)

var (
	xinput           = syscall.NewLazyDLL("xinput1_4.dll")
	pXInputGetState  = xinput.NewProc("XInputGetState")
	padMu            sync.Mutex
	padNext          [4]time.Time // une prise vide est lente à lire : revue toutes les 3 s
	padBits          = map[uint16]string{1: "up", 2: "down", 4: "left", 8: "right", 0x10: "start", 0x20: "back", 0x40: "ls", 0x80: "rs", 0x100: "lb", 0x200: "rb", 0x1000: "a", 0x2000: "b", 0x4000: "x", 0x8000: "y"}
	pSHQueryUserNote = syscall.NewLazyDLL("shell32.dll").NewProc("SHQueryUserNotificationState")
)

func (p *winPlatform) PadButtons() []string {
	if pXInputGetState.Find() != nil {
		return nil
	}
	padMu.Lock()
	defer padMu.Unlock()
	now := time.Now()
	for i := range padNext {
		if now.Before(padNext[i]) {
			continue
		}
		var st struct {
			Packet         uint32
			Buttons        uint16
			LT, RT         uint8
			LX, LY, RX, RY int16
		}
		if r, _, _ := pXInputGetState.Call(uintptr(i), uintptr(unsafe.Pointer(&st))); r != 0 {
			padNext[i] = now.Add(3 * time.Second)
			continue
		}
		var out []string
		for bit, name := range padBits {
			if st.Buttons&bit != 0 {
				out = append(out, name)
			}
		}
		if st.LT > 100 {
			out = append(out, "lt")
		}
		if st.RT > 100 {
			out = append(out, "rt")
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// MouseCorner : le coin de l'écran où est la souris ("" ailleurs, bouton
// enfoncé, ou appli en plein écran).
func (p *winPlatform) MouseCorner() string {
	var pt point
	if r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return ""
	}
	r := winRect{pt.x, pt.y, pt.x + 1, pt.y + 1}
	mon, _, _ := pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 2)
	var mi monitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return ""
	}
	c := cornerOf(int(pt.x), int(pt.y), int(mi.Monitor[0]), int(mi.Monitor[1]), int(mi.Monitor[2]), int(mi.Monitor[3]))
	if c == "" {
		return ""
	}
	for _, vk := range []uintptr{1, 2, 4} {
		if s, _, _ := pGetAsyncKeyState.Call(vk); s&0x8000 != 0 {
			return ""
		}
	}
	var q int32
	if hr, _, _ := pSHQueryUserNote.Call(uintptr(unsafe.Pointer(&q))); hr == 0 && q >= 2 && q <= 4 {
		return "" // jeu, vidéo ou présentation en plein écran
	}
	return c
}
