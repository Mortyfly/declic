//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Surveillance du clavier pour les abréviations : crochet clavier bas
// niveau (comme AutoHotkey ou espanso), dans son propre fil avec sa boucle de
// messages. Seuls les derniers caractères tapés sont gardés, en mémoire.

var (
	pSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pToUnicodeEx         = user32.NewProc("ToUnicodeEx")
	pGetKeyboardLayout   = user32.NewProc("GetKeyboardLayout")
	pGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	pSendInput           = user32.NewProc("SendInput")
	pPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
	pGetCurrentThreadId  = kernel32.NewProc("GetCurrentThreadId")
	pGetKeyState         = user32.NewProc("GetKeyState")
)

type kbdllHook struct {
	VkCode, ScanCode, Flags, Time uint32
	Extra                         uintptr
}

type keybdInput struct {
	Vk    uint16
	Scan  uint16
	Flags uint32
	Time  uint32
	Extra uintptr
}

type kbInput struct {
	Type uint32
	_    uint32
	Ki   keybdInput
	_    [8]byte
}

type textExpander struct {
	mu       sync.Mutex
	x        expander
	expand   func(string) string
	thread   uintptr // fil du crochet (pour l'arrêter)
	running  bool
	lastWin  uintptr
	sending  bool
	callback uintptr

	// Touche Windows seule → mini-lanceur.
	winOn    bool
	winOpen  func()
	winDown  bool
	winOther bool
}

var (
	tx        = &textExpander{}
	winKeyLog sync.Once // une trace par session pour le diagnostic, pas à chaque appui
)

func (p *winPlatform) SetAbbreviations(list []Abbrev, expand func(string) string) {
	tx.mu.Lock()
	tx.expand = expand
	tx.mu.Unlock()
	tx.x.Set(list)
	tx.apply()
}

func (p *winPlatform) SetWinKeyLauncher(on bool, open func()) {
	tx.mu.Lock()
	tx.winOn, tx.winOpen = on, open
	tx.mu.Unlock()
	tx.apply()
}

// apply : le crochet clavier ne tourne que s'il sert (abréviations ou touche Windows).
func (t *textExpander) apply() {
	t.mu.Lock()
	need := t.winOn || t.x.Active()
	t.mu.Unlock()
	if need {
		t.start()
	} else {
		t.stop()
	}
}

func (t *textExpander) start() {
	t.mu.Lock()
	if t.running {
		t.mu.Unlock()
		return
	}
	t.running = true
	if t.callback == 0 {
		t.callback = syscall.NewCallback(t.hook)
	}
	t.mu.Unlock()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		tid, _, _ := pGetCurrentThreadId.Call()
		mod, _, _ := pGetModuleHandleW.Call(0)
		h, _, err := pSetWindowsHookExW.Call(13, t.callback, mod, 0) // WH_KEYBOARD_LL
		if h == 0 {
			logf("abréviations : surveillance du clavier impossible (%v)", err)
			t.mu.Lock()
			t.running = false
			t.mu.Unlock()
			return
		}
		t.mu.Lock()
		if !t.running { // coupé pendant le démarrage
			t.mu.Unlock()
			pUnhookWindowsHookEx.Call(h)
			return
		}
		t.thread = tid
		winOn := t.winOn
		t.mu.Unlock()
		logf("surveillance du clavier active (abréviations : %v, touche Windows seule : %v)", t.x.Active(), winOn)
		var m msgT
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if r == 0 || int32(r) == -1 {
				break
			}
		}
		pUnhookWindowsHookEx.Call(h)
		logf("abréviations : arrêtées")
	}()
}

func (t *textExpander) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.running {
		return
	}
	if t.thread != 0 {
		pPostThreadMessageW.Call(t.thread, 0x0012, 0, 0) // WM_QUIT
	}
	t.running, t.thread = false, 0
}

func keyDown(vk uintptr) bool {
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

func (t *textExpander) hook(code int, wparam uintptr, k *kbdllHook) uintptr {
	defer func() {
		if p := recover(); p != nil {
			logf("abréviations : erreur interne %v", p)
		}
	}()
	if code == 0 && k != nil && k.Flags&0x10 == 0 { // ignore les touches simulées (dont les nôtres)
		if t.winKey(wparam, k) {
			return 1 // touche Windows relâchée seule : avalée, le lanceur s'ouvre
		}
		if (wparam == 0x100 || wparam == 0x104) && t.x.Active() { // WM_KEYDOWN, WM_SYSKEYDOWN
			t.onKey(k)
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, uintptr(code), wparam, uintptr(unsafe.Pointer(k)))
	return r
}

func (t *textExpander) onKey(k *kbdllHook) {
	// Changement de fenêtre : on repart de zéro.
	if w, _, _ := pGetForegroundWindow.Call(); w != t.lastWin {
		t.lastWin = w
		t.x.Reset()
	}
	switch k.VkCode {
	case 0x08: // Retour arrière
		t.x.Backspace()
		return
	case 0x10, 0x11, 0x12, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x14: // Maj, Ctrl, Alt, Verr. Maj seules
		return
	case 0x0D, 0x09, 0x1B, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2E: // Entrée, Tab, Échap, flèches…
		t.x.Reset()
		return
	}
	ctrl, alt := keyDown(0x11), keyDown(0x12)
	if (ctrl || alt) && !(ctrl && alt) { // Ctrl+… ou Alt+… : raccourci, pas du texte (Ctrl+Alt = AltGr)
		t.x.Reset()
		return
	}
	if keyDown(0x5B) || keyDown(0x5C) { // touche Windows
		t.x.Reset()
		return
	}
	var state [256]byte
	if keyDown(0x10) {
		state[0x10] = 0x80
	}
	if ctrl {
		state[0x11] = 0x80
	}
	if alt {
		state[0x12] = 0x80
	}
	if r, _, _ := pGetKeyState.Call(0x14); r&1 != 0 {
		state[0x14] = 0x01
	}
	var tid uintptr
	if w := t.lastWin; w != 0 {
		tid, _, _ = pGetWindowThreadProcessId.Call(w, 0)
	}
	hkl, _, _ := pGetKeyboardLayout.Call(tid)
	var buf [8]uint16
	// Drapeau 0x4 : ne touche pas à l'état du clavier (les touches mortes ^ ¨ restent intactes).
	n, _, _ := pToUnicodeEx.Call(uintptr(k.VkCode), uintptr(k.ScanCode), uintptr(unsafe.Pointer(&state[0])), uintptr(unsafe.Pointer(&buf[0])), 8, 0x4, hkl)
	if int32(n) <= 0 {
		return
	}
	for _, r := range utf16.Decode(buf[:n]) {
		if a, after, ok := t.x.Feed(r); ok {
			go t.replace(a, after)
			return
		}
	}
}

// winKey : la touche Windows appuyée puis relâchée seule ouvre le lanceur.
// Avec une autre touche (Win+E, Win+D, Win+Maj+S…), rien ne change. Pour que
// le menu Démarrer ne s'ouvre pas, on glisse une touche neutre avant le
// relâchement, comme AutoHotkey.
func (t *textExpander) winKey(wparam uintptr, k *kbdllHook) bool {
	t.mu.Lock()
	on, open := t.winOn, t.winOpen
	t.mu.Unlock()
	isWin := k.VkCode == 0x5B || k.VkCode == 0x5C
	down := wparam == 0x100 || wparam == 0x104
	if !on {
		t.winDown = false
		return false
	}
	switch {
	case isWin && down:
		if !t.winDown {
			t.winDown, t.winOther = true, false
		}
	case isWin && !down:
		alone := t.winDown && !t.winOther
		t.winDown = false
		if alone && open != nil {
			vk := uint16(k.VkCode)
			winKeyLog.Do(func() { logf("touche Windows seule : ouverture du mini-lanceur (premier appui depuis le démarrage)") })
			go func() {
				// Touche neutre (0xE8, non attribuée), puis le relâchement de Windows.
				sendInputs([]kbInput{vkInput(0xE8, false), vkInput(0xE8, true), vkInput(vk, true)})
				open()
			}()
			return true
		}
	case down && t.winDown:
		t.winOther = true
	}
	return false
}

// replace efface l'abréviation tapée puis tape le texte complet.
func (t *textExpander) replace(a Abbrev, after string) {
	t.mu.Lock()
	if t.sending {
		t.mu.Unlock()
		return
	}
	t.sending = true
	expand := t.expand
	t.mu.Unlock()
	defer func() { t.mu.Lock(); t.sending = false; t.mu.Unlock() }()
	text := a.Text
	if expand != nil {
		text = expand(text)
	}
	text += after
	time.Sleep(25 * time.Millisecond) // laisse arriver le dernier caractère tapé
	var in []kbInput
	for range []rune(a.Key + after) {
		in = append(in, vkInput(0x08, false), vkInput(0x08, true))
	}
	sendInputs(in)
	in = in[:0]
	prevCR := false
	for _, r := range text {
		switch r {
		case '\r':
			prevCR = true
			in = append(in, vkInput(0x0D, false), vkInput(0x0D, true))
			continue
		case '\n':
			if !prevCR {
				in = append(in, vkInput(0x0D, false), vkInput(0x0D, true))
			}
		case '\t':
			in = append(in, vkInput(0x09, false), vkInput(0x09, true))
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				in = append(in, uniInput(u, false), uniInput(u, true))
			}
		}
		prevCR = false
		if len(in) >= 200 {
			sendInputs(in)
			in = in[:0]
		}
	}
	sendInputs(in)
}

func vkInput(vk uint16, up bool) kbInput {
	f := uint32(0)
	if up {
		f = 0x2
	}
	return kbInput{Type: 1, Ki: keybdInput{Vk: vk, Flags: f}}
}

func uniInput(u uint16, up bool) kbInput {
	f := uint32(0x4) // KEYEVENTF_UNICODE
	if up {
		f |= 0x2
	}
	return kbInput{Type: 1, Ki: keybdInput{Scan: u, Flags: f}}
}

func sendInputs(in []kbInput) {
	if len(in) == 0 {
		return
	}
	pSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	time.Sleep(5 * time.Millisecond)
}

func (p *winPlatform) ActiveWindow() uintptr { return targetWindow() }

func (p *winPlatform) CopyCombo(h uintptr) string {
	switch windowClass(h) {
	case "ConsoleWindowClass", "CASCADIA_HOSTING_WINDOW_CLASS", "mintty", "PuTTY", "VirtualConsoleClass":
		return "ctrl+insert"
	}
	return "ctrl+c"
}

var pAttachThreadInput = user32.NewProc("AttachThreadInput")

// FocusWindow remet l'appli devant SANS appui simulé sur Alt : dans les
// navigateurs (Chrome, Brave, Edge), un Alt seul sélectionne le bouton du
// menu au lieu du champ où se trouvait le texte.
func (p *winPlatform) FocusWindow(h uintptr) { focusWindow(h) }

func focusWindow(h uintptr) {
	if h == 0 {
		return
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWindow.Call(h, 9)
	}
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == h {
		return
	}
	cur, _, _ := pGetCurrentThreadId.Call()
	fgThread, _, _ := pGetWindowThreadProcessId.Call(fg, 0)
	if fgThread != 0 && fgThread != cur {
		pAttachThreadInput.Call(cur, fgThread, 1)
		defer pAttachThreadInput.Call(cur, fgThread, 0)
	}
	pSetForegroundWindow.Call(h)
	pBringWindowToTop.Call(h)
	if now, _, _ := pGetForegroundWindow.Call(); now != h {
		// Dernier recours : une touche sans effet (F24) donne le droit de passer devant.
		keyEvent(0x87, false)
		keyEvent(0x87, true)
		pSetForegroundWindow.Call(h)
	}
}

// WaitKeysUp attend que l'utilisateur ait relâché Ctrl, Alt, Maj et Windows
// (sinon Ctrl+C envoyé pendant Ctrl+Maj+… devient Ctrl+Maj+C).
func (p *winPlatform) WaitKeysUp(max time.Duration) {
	end := time.Now().Add(max)
	for time.Now().Before(end) {
		if !keyDown(0x10) && !keyDown(0x11) && !keyDown(0x12) && !keyDown(0x5B) && !keyDown(0x5C) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}
