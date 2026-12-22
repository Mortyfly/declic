package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Écoute des gestes pendant un enregistrement : deux crochets (clavier et
// souris) posés au départ et retirés à l'arrêt, et une pastille toujours
// visible qui le dit. Les crochets ne font que noter ; l'accessibilité de
// Windows est interrogée à part, pour ne pas ralentir la souris.

var (
	pWindowFromPoint    = user32.NewProc("WindowFromPoint")
	pGetAncestor        = user32.NewProc("GetAncestor")
	pBeginPaint         = user32.NewProc("BeginPaint")
	pEndPaint           = user32.NewProc("EndPaint")
	pFillRect           = user32.NewProc("FillRect")
	pDrawTextW          = user32.NewProc("DrawTextW")
	pSetWindowRgn       = user32.NewProc("SetWindowRgn")
	pDestroyWindow      = user32.NewProc("DestroyWindow")
	pGetWindowClient    = user32.NewProc("GetClientRect")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
)

type rawGesture struct {
	at     time.Time
	mouse  string // down/up du bouton : click, right, middle ; "" : clavier
	up     bool
	pt     point
	vk     uint16
	text   string
	ctrl   bool
	alt    bool
	shift  bool
	win    bool
	window uintptr
	stop   bool
}

type gestureWatch struct {
	raw    chan rawGesture
	finish func()
	thread uintptr
	dead   uint16 // touche morte en attente (^ ¨ …)
}

var (
	gw       *gestureWatch // seul enregistrement en cours
	gwMu     sync.Mutex
	gwKeyCb  uintptr
	gwMouCb  uintptr
	gwPillCb uintptr
	gwOnce   sync.Once

	gwInjected bool // essais : gestes simulés acceptés
)

type msllHook struct {
	Pt                 point
	Data, Flags, Time_ uint32
	Extra              uintptr
}

func gwCurrent() *gestureWatch {
	gwMu.Lock()
	defer gwMu.Unlock()
	return gw
}

func (w *gestureWatch) push(r rawGesture) {
	r.at = time.Now()
	select {
	case w.raw <- r:
	default: // le crochet ne doit jamais attendre
	}
}

func gwKey(code int, wparam uintptr, k *kbdllHook) uintptr {
	if w := gwCurrent(); w != nil && code == 0 && k != nil && (k.Flags&0x10 == 0 || gwInjected) && (wparam == 0x100 || wparam == 0x104) {
		w.onKey(k)
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(code), wparam, uintptr(unsafe.Pointer(k)))
	return r
}

func gwMouse(code int, wparam uintptr, m *msllHook) uintptr {
	if w := gwCurrent(); w != nil && code == 0 && m != nil && (m.Flags&1 == 0 || gwInjected) {
		op, up := "", false
		switch wparam {
		case 0x201:
			op = "click"
		case 0x202:
			op, up = "click", true
		case 0x204:
			op = "right"
		case 0x207:
			op = "middle"
		}
		if op != "" {
			h, _, _ := pWindowFromPoint.Call(uintptr(uint32(m.Pt.x)) | uintptr(uint32(m.Pt.y))<<32)
			root, _, _ := pGetAncestor.Call(h, 2) // GA_ROOT
			w.push(rawGesture{mouse: op, up: up, pt: m.Pt, window: root})
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(code), wparam, uintptr(unsafe.Pointer(m)))
	return r
}

var deadKeys = map[string]string{
	"^a": "â", "^e": "ê", "^i": "î", "^o": "ô", "^u": "û", "¨a": "ä", "¨e": "ë", "¨i": "ï", "¨o": "ö", "¨u": "ü", "¨y": "ÿ",
	"`a": "à", "`e": "è", "`i": "ì", "`o": "ò", "`u": "ù", "´a": "á", "´e": "é", "´i": "í", "´o": "ó", "´u": "ú", "~a": "ã", "~n": "ñ", "~o": "õ",
	"^A": "Â", "^E": "Ê", "^I": "Î", "^O": "Ô", "^U": "Û", "¨A": "Ä", "¨E": "Ë", "¨I": "Ï", "¨O": "Ö", "¨U": "Ü",
	"`A": "À", "`E": "È", "´A": "Á", "´E": "É", "´I": "Í", "´O": "Ó", "´U": "Ú", "~A": "Ã", "~N": "Ñ", "~O": "Õ",
}

func (w *gestureWatch) onKey(k *kbdllHook) {
	switch k.VkCode {
	case 0x10, 0x11, 0x12, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x14, 0x5B, 0x5C, 0x90, 0x91: // modificateurs seuls
		return
	}
	fg, _, _ := pGetForegroundWindow.Call()
	r := rawGesture{vk: uint16(k.VkCode), window: fg, ctrl: keyDown(0x11), alt: keyDown(0x12), shift: keyDown(0x10), win: keyDown(0x5B) || keyDown(0x5C)}
	if altGr := r.ctrl && r.alt; !r.win && (altGr || !r.ctrl && !r.alt) {
		var state [256]byte
		for vk, on := range map[int]bool{0x10: r.shift, 0x11: r.ctrl, 0x12: r.alt} {
			if on {
				state[vk] = 0x80
			}
		}
		if s, _, _ := pGetKeyState.Call(0x14); s&1 != 0 {
			state[0x14] = 1
		}
		tid, _, _ := pGetWindowThreadProcessId.Call(fg, 0)
		hkl, _, _ := pGetKeyboardLayout.Call(tid)
		var buf [8]uint16
		// Drapeau 0x4 : l'état du clavier (touches mortes) n'est pas touché.
		n, _, _ := pToUnicodeEx.Call(uintptr(k.VkCode), uintptr(k.ScanCode), uintptr(unsafe.Pointer(&state[0])), uintptr(unsafe.Pointer(&buf[0])), 8, 0x4, hkl)
		switch c := int32(n); {
		case c < 0:
			w.dead = buf[0]
			return
		case c > 0 && buf[0] >= 0x20 && buf[0] != 0x7F:
			r.text = string(utf16.Decode(buf[:c]))
			if d := w.dead; d != 0 {
				w.dead = 0
				if v, ok := deadKeys[string(rune(d))+r.text]; ok {
					r.text = v
				} else if r.text == " " {
					r.text = string(rune(d))
				} else {
					r.text = string(rune(d)) + r.text
				}
			}
			r.ctrl, r.alt = false, false
		}
	}
	w.push(r)
}

// gestureKeyName : le nom d'une touche, tel que l'étape « Touches » l'attend.
func gestureKeyName(vk uint16) string {
	for _, n := range []string{"enter", "esc", "tab", "space", "backspace", "delete", "insert", "home", "end", "pageup", "pagedown", "left", "right", "up", "down", "printscreen", "plus", "minus", "comma", "period",
		"numpad0", "numpad1", "numpad2", "numpad3", "numpad4", "numpad5", "numpad6", "numpad7", "numpad8", "numpad9"} {
		if vkNames[n] == vk {
			return n
		}
	}
	switch {
	case vk >= 'A' && vk <= 'Z', vk >= '0' && vk <= '9':
		return strings.ToLower(string(rune(vk)))
	case vk >= 0x70 && vk <= 0x87:
		return "f" + itoa(int(vk-0x70)+1)
	}
	return ""
}

// Barre des tâches, menu Démarrer, Alt+Tab : seule compte l'appli qui en sort.
func shellWindow(proc, class string) bool {
	switch strings.ToLower(proc) {
	case "searchhost.exe", "searchapp.exe", "startmenuexperiencehost.exe", "shellexperiencehost.exe", "shellhost.exe", "textinputhost.exe", "lockapp.exe":
		return true
	case "explorer.exe":
		return class != "CabinetWClass" && class != "Progman" && class != "WorkerW" && class != "#32770"
	}
	return false
}

var (
	secretApps = []string{"1password.exe", "bitwarden.exe", "keepass.exe", "keepassxc.exe", "dashlane.exe", "nordpass.exe", "protonpass.exe", "lastpass.exe", "credentialuibroker.exe", "consent.exe", "logonui.exe"}
	webApps    = []string{"chrome.exe", "msedge.exe", "brave.exe", "opera.exe", "vivaldi.exe", "firefox.exe", "arc.exe"}
)

// secretFocus : le champ actif n'est pas, à coup sûr, un champ de texte ordinaire.
func secretFocus(ua uintptr, proc string) bool {
	proc = strings.ToLower(proc)
	if ua == 0 || slices.Contains(secretApps, proc) {
		return true
	}
	var e uintptr
	if comCall(ua, 8, uintptr(unsafe.Pointer(&e))) != 0 || e == 0 { // GetFocusedElement
		return true
	}
	el := uiaElem(e)
	defer el.release()
	if el.password() || secretName(el.name()) {
		return true
	}
	switch el.kind() {
	case 50004, 50003: // champ, liste modifiable
		return false
	case 50030: // document : un éditeur de texte, mais pas une page web dont le champ n'est pas encore connu
		return slices.Contains(webApps, proc)
	}
	return true
}

func (p *winPlatform) WatchGestures(emit func(Gesture), finish func()) (func(), error) {
	gwOnce.Do(func() {
		gwKeyCb = syscall.NewCallback(gwKey)
		gwMouCb = syscall.NewCallback(gwMouse)
		gwPillCb = syscall.NewCallback(gwPill)
	})
	w := &gestureWatch{raw: make(chan rawGesture, 4096), finish: finish}
	open := map[string]bool{}
	for _, x := range p.WindowStates() {
		open[normProc(x.Process)] = true
	}
	ready := make(chan error, 1)
	hooksOff := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(hooksOff)
		w.thread, _, _ = pGetCurrentThreadId.Call()
		pill, err := newPill(T("Gestes en cours d'enregistrement") + "   ■ " + T("Arrêter"))
		if err != nil {
			ready <- err
			return
		}
		defer pDestroyWindow.Call(pill)
		gwMu.Lock()
		gw = w
		gwMu.Unlock()
		defer func() { gwMu.Lock(); gw = nil; gwMu.Unlock() }()
		mod, _, _ := pGetModuleHandleW.Call(0)
		hk, _, _ := pSetWindowsHookExW.Call(13, gwKeyCb, mod, 0)
		hm, _, _ := pSetWindowsHookExW.Call(14, gwMouCb, mod, 0)
		defer pUnhookWindowsHookEx.Call(hk)
		defer pUnhookWindowsHookEx.Call(hm)
		if hk == 0 || hm == 0 {
			ready <- errors.New(T("Windows refuse l'écoute des gestes"))
			return
		}
		ready <- nil
		var m msgT
		for {
			if r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); r == 0 || int32(r) == -1 {
				return
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	if err := <-ready; err != nil {
		return nil, err
	}
	logf("enregistrement des gestes : démarré")
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = onCOMThread(func() error {
			var ua uintptr
			pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomaton)), 0, 1, uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&ua)))
			if ua != 0 {
				defer comRelease(ua)
			}
			g := gestureReader{ua: ua, emit: emit, open: open}
			secretFocus(ua, "") // premier appel, le plus lent
			for r := range w.raw {
				if r.stop {
					return nil
				}
				g.read(r)
			}
			return nil
		})
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			pPostThreadMessageW.Call(w.thread, 0x0012, 0, 0) // WM_QUIT : crochets retirés, pastille fermée
			<-hooksOff
			w.raw <- rawGesture{stop: true}
			select {
			case <-done:
			case <-time.After(5 * time.Second): // une appli bloquée ne retient pas l'arrêt
			}
			logf("enregistrement des gestes : arrêté")
		})
	}, nil
}

type gestureReader struct {
	ua   uintptr
	emit func(Gesture)
	open map[string]bool
	down *Gesture // clic gauche enfoncé, dans l'attente du relâchement
	pt   point
}

func (g *gestureReader) read(r rawGesture) {
	if r.up {
		if g.down != nil {
			d := *g.down
			g.down = nil
			if dx, dy := r.pt.x-g.pt.x, r.pt.y-g.pt.y; dx*dx+dy*dy > 20*20 {
				d.Op, d.Name = "drag", ""
			}
			g.emit(d)
		}
		return
	}
	path := windowProcessPath(r.window)
	proc := filepath.Base(path)
	var pid uint32
	pGetWindowThreadProcessId.Call(r.window, uintptr(unsafe.Pointer(&pid)))
	if path == "" || int(pid) == os.Getpid() || isOwnWindow(WindowState{Target: path}) || shellWindow(proc, windowClass(r.window)) {
		return
	}
	out := Gesture{At: r.at, Proc: strings.TrimSuffix(normProc(proc), ".exe"), New: !g.open[normProc(proc)]}
	if out.New {
		if out.Target = windowAppID(r.window); out.Target != "" {
			out.Target = `shell:AppsFolder\` + out.Target
		} else {
			out.Target = path
		}
	}
	switch {
	case r.mouse != "":
		var rc winRect
		pGetWindowRect.Call(r.window, uintptr(unsafe.Pointer(&rc)))
		out.Kind, out.Op, out.X, out.Y = "click", r.mouse, int(r.pt.x-rc.Left), int(r.pt.y-rc.Top)
		if r.mouse == "click" {
			out.Name = g.nameAt(r.pt)
			g.down, g.pt = &out, r.pt
			return
		}
	case r.text != "" || r.vk == 0x08 && !r.ctrl && !r.alt && !r.win:
		out.Kind, out.Text = "text", r.text
		if r.text == "" {
			out.Text = "\b"
		}
		// En retard sur la frappe, le champ interrogé ne serait plus le bon.
		if time.Since(r.at) > 300*time.Millisecond || secretFocus(g.ua, proc) {
			out.Text, out.Secret = "", true
		}
	default:
		key := gestureKeyName(r.vk)
		if key == "" || r.win && r.vk == 0x09 || r.alt && r.vk == 0x09 {
			return
		}
		var l []string
		for _, m := range []struct {
			on bool
			n  string
		}{{r.ctrl, "ctrl"}, {r.alt, "alt"}, {r.shift, "shift"}, {r.win, "win"}} {
			if m.on {
				l = append(l, m.n)
			}
		}
		out.Kind, out.Combo = "key", strings.Join(append(l, key), "+")
	}
	g.emit(out)
}

// nameAt : le texte du bouton sous ce point ("" si ce n'en est pas un).
func (g *gestureReader) nameAt(pt point) string {
	if g.ua == 0 {
		return ""
	}
	var e uintptr
	if comCall(g.ua, 7, uintptr(uint32(pt.x))|uintptr(uint32(pt.y))<<32, uintptr(unsafe.Pointer(&e))) != 0 || e == 0 { // ElementFromPoint
		return ""
	}
	el := uiaElem(e)
	defer el.release()
	c := clickableAround(g.ua, el)
	if c == 0 {
		return ""
	}
	defer c.release()
	if n := strings.TrimSpace(c.name()); len([]rune(n)) <= 60 && !strings.ContainsAny(n, "\r\n") && c.kind() != 50003 {
		return n
	}
	return ""
}

// ---------------------------------------------------------------------------
// Pastille « enregistrement en cours »

var pillText string

type paintStruct struct {
	HDC      uintptr
	Erase    int32
	Paint    winRect
	Restore  int32
	Update   int32
	Reserved [32]byte
}

func newPill(text string) (uintptr, error) {
	pillText = text
	hinst, _, _ := pGetModuleHandleW.Call(0)
	name := utf16p("DeclicGestes")
	hand, _, _ := pLoadCursorW.Call(0, 32649) // IDC_HAND
	wc := wndClassExW{lpfnWndProc: gwPillCb, hInstance: hinst, hCursor: hand, lpszClassName: name}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))) // déjà enregistrée la deuxième fois
	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		dpi, _, _ = pGetDpiForSystem.Call()
	}
	sc := func(v int32) uintptr { return uintptr(v * int32(dpi) / 96) }
	ww, hh := sc(int32(90+7*len([]rune(text)))), sc(38)
	x := (uintptr(metric(0)) - ww) / 2
	// TOPMOST | TOOLWINDOW | NOACTIVATE : devant, hors de la barre des tâches, sans prendre le clavier.
	h, _, err := pCreateWindowExW.Call(0x8|0x80|0x08000000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf16p("Declic"))), 0x80000000, x, sc(10), ww, hh, 0, 0, hinst, 0)
	if h == 0 {
		return 0, err
	}
	rgn, _, _ := pCreateRoundRectRgn.Call(0, 0, ww+1, hh+1, hh, hh)
	pSetWindowRgn.Call(h, rgn, 1)
	pShowWindow.Call(h, 4)
	return h, nil
}

func gwPill(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x000F: // WM_PAINT
		var ps paintStruct
		dc, _, _ := pBeginPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
		var r winRect
		pGetWindowClient.Call(h, uintptr(unsafe.Pointer(&r)))
		bg, _, _ := pCreateSolidBrush.Call(0x2A2096)
		pFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), bg)
		pDeleteObject.Call(bg)
		size := -(r.Bottom * 15 / 38)
		font, _, _ := pCreateFontW.Call(uintptr(size), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16p("Segoe UI"))))
		old, _, _ := pSelectObject.Call(dc, font)
		pSetBkMode.Call(dc, 1)
		draw := func(s string, color uintptr, rc winRect, flags uintptr) {
			pSetTextColor.Call(dc, color)
			u := syscall.StringToUTF16(s)
			pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&rc)), flags)
		}
		pad := r.Bottom * 16 / 38
		draw("●", 0xFFFFFF, winRect{pad, 0, r.Right, r.Bottom}, 0x24) // VCENTER | SINGLELINE
		draw(pillText, 0xFFFFFF, winRect{pad + r.Bottom*20/38, 0, r.Right - pad/2, r.Bottom}, 0x24)
		pSelectObject.Call(dc, old)
		pDeleteObject.Call(font)
		pEndPaint.Call(h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x0021: // WM_MOUSEACTIVATE
		return 3 // MA_NOACTIVATE
	case 0x0202: // WM_LBUTTONUP
		if w := gwCurrent(); w != nil {
			w.finish()
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}
