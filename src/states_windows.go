//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// États de Windows pour les boutons à états : son et micro (Core Audio),
// Wi-Fi (API WLAN, et radios WinRT pour changer), langue du clavier, thème,
// lecture en cours (contrôles multimédias de Windows).

var (
	wlanapi                 = syscall.NewLazyDLL("wlanapi.dll")
	pWlanOpenHandle         = wlanapi.NewProc("WlanOpenHandle")
	pWlanCloseHandle        = wlanapi.NewProc("WlanCloseHandle")
	pWlanEnumInterfaces     = wlanapi.NewProc("WlanEnumInterfaces")
	pWlanQueryInterface     = wlanapi.NewProc("WlanQueryInterface")
	pWlanFreeMemory         = wlanapi.NewProc("WlanFreeMemory")
	pGetKeyboardLayoutList  = user32.NewProc("GetKeyboardLayoutList")
	pLCIDToLocaleName       = kernel32.NewProc("LCIDToLocaleName")
	pGetLocaleInfoEx        = kernel32.NewProc("GetLocaleInfoEx")
	combase                 = syscall.NewLazyDLL("combase.dll")
	pRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	pWindowsCreateString    = combase.NewProc("WindowsCreateString")
	pWindowsDeleteString    = combase.NewProc("WindowsDeleteString")

	clsidMMDeviceEnumerator = parseGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator  = parseGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioEndpointVolume = parseGUID("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	iidMediaManagerStatics  = parseGUID("{2050C4EE-11A0-57DE-AED7-C97C70338245}")
	iidIAsyncInfo           = parseGUID("{00000036-0000-0000-C000-000000000046}")
)

// vtbl : adresse de la méthode i d'un objet COM.
func vtbl(obj uintptr, i int) uintptr {
	return (**(***[1 << 10]uintptr)(unsafe.Pointer(&obj)))[i]
}

// peek32 lit un entier dans une mémoire rendue par Windows.
func peek32(addr uintptr) uint32 { return **(**uint32)(unsafe.Pointer(&addr)) }

// onCOMThread exécute f sur un fil verrouillé avec COM initialisé.
func onCOMThread(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, 0); r == 0 || r == 1 { // multithread
		defer pCoUninitialize.Call()
	}
	return f()
}

// ---------------------------------------------------------------------------
// Son et micro : IAudioEndpointVolume du périphérique par défaut.

func withEndpointVolume(capture bool, f func(vol uintptr) error) error {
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
		var dev uintptr
		hr, _, _ = syscall.SyscallN(vtbl(en, 4), en, flow, 0, uintptr(unsafe.Pointer(&dev))) // GetDefaultAudioEndpoint
		if hr != 0 || dev == 0 {
			if capture {
				return errors.New(T("aucun micro trouvé"))
			}
			return errors.New(T("aucune sortie audio trouvée"))
		}
		defer comRelease(dev)
		var vol uintptr
		hr, _, _ = syscall.SyscallN(vtbl(dev, 3), dev, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), 23, 0, uintptr(unsafe.Pointer(&vol))) // Activate
		if hr != 0 || vol == 0 {
			return fmt.Errorf(T("volume inaccessible (0x%X)"), uint32(hr))
		}
		defer comRelease(vol)
		return f(vol)
	})
}

func (p *winPlatform) AudioMuted(capture bool) (bool, error) {
	var m int32
	err := withEndpointVolume(capture, func(vol uintptr) error {
		if hr, _, _ := syscall.SyscallN(vtbl(vol, 15), vol, uintptr(unsafe.Pointer(&m))); hr != 0 { // GetMute
			return fmt.Errorf("GetMute 0x%X", uint32(hr))
		}
		return nil
	})
	return m != 0, err
}

func (p *winPlatform) SetAudioMuted(capture, mute bool) error {
	b := uintptr(0)
	if mute {
		b = 1
	}
	return withEndpointVolume(capture, func(vol uintptr) error {
		if hr, _, _ := syscall.SyscallN(vtbl(vol, 14), vol, b, 0); hr != 0 { // SetMute
			return fmt.Errorf(T("Windows refuse de couper le son (0x%X)"), uint32(hr))
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Wi-Fi : lecture par l'API WLAN (rapide), changement par les radios WinRT.

func (p *winPlatform) WifiRadio() (bool, error) {
	if pWlanOpenHandle.Find() != nil {
		return false, errors.New(T("pas de Wi-Fi sur ce PC"))
	}
	var ver uint32
	var h uintptr
	if r, _, _ := syscall.SyscallN(pWlanOpenHandle.Addr(), 2, 0, uintptr(unsafe.Pointer(&ver)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return false, errors.New(T("service Wi-Fi de Windows arrêté"))
	}
	defer pWlanCloseHandle.Call(h, 0)
	var list uintptr
	if r, _, _ := syscall.SyscallN(pWlanEnumInterfaces.Addr(), h, 0, uintptr(unsafe.Pointer(&list))); r != 0 || list == 0 {
		return false, errors.New(T("pas de Wi-Fi sur ce PC"))
	}
	defer pWlanFreeMemory.Call(list)
	n := peek32(list)
	if n == 0 {
		return false, errors.New(T("pas de Wi-Fi sur ce PC"))
	}
	const itemSize = 16 + 512 + 4 // GUID, description, état
	for i := uintptr(0); i < uintptr(n); i++ {
		guidPtr := list + 8 + i*itemSize
		var size uint32
		var data uintptr
		if r, _, _ := syscall.SyscallN(pWlanQueryInterface.Addr(), h, guidPtr, 4 /* radio_state */, 0,
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0); r != 0 || data == 0 {
			continue
		}
		phys := peek32(data)
		on := false
		for k := uintptr(0); k < uintptr(min(phys, 64)); k++ {
			base := data + 4 + k*12
			sw := peek32(base + 4)
			hw := peek32(base + 8)
			if sw == 1 && hw == 1 {
				on = true
			}
		}
		pWlanFreeMemory.Call(data)
		if on {
			return true, nil
		}
	}
	return false, nil
}

const radioScript = `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTask = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
function Await($op, $type) { $t = $asTask.MakeGenericMethod($type).Invoke($null, @($op)); $t.Wait(-1) | Out-Null; $t.Result }
[Windows.Devices.Radios.Radio,Windows.System.Devices,ContentType=WindowsRuntime] | Out-Null
[Windows.Devices.Radios.RadioAccessStatus,Windows.System.Devices,ContentType=WindowsRuntime] | Out-Null
$access = Await ([Windows.Devices.Radios.Radio]::RequestAccessAsync()) ([Windows.Devices.Radios.RadioAccessStatus])
if ($access -ne 'Allowed') { "ACCESS:$access"; exit }
$radios = Await ([Windows.Devices.Radios.Radio]::GetRadiosAsync()) ([System.Collections.Generic.IReadOnlyList[Windows.Devices.Radios.Radio]])
$r = $radios | Where-Object { $_.Kind -eq $kind } | Select-Object -First 1
if (-not $r) { "NORADIO"; exit }
$res = Await ($r.SetStateAsync($state)) ([Windows.Devices.Radios.RadioAccessStatus])
"RES:$res"
`

func (p *winPlatform) setRadio(kind string, on bool) error {
	state := "Off"
	if on {
		state = "On"
	}
	out, err := p.runPS("$kind = "+psQuote(kind)+"\n$state = "+psQuote(state)+"\n"+radioScript, 30*time.Second)
	out = strings.TrimSpace(out)
	switch {
	case err != nil:
		return fmt.Errorf(T("changement du Wi-Fi impossible : %v"), err)
	case strings.Contains(out, "NORADIO"):
		return errors.New(T("pas de Wi-Fi sur ce PC"))
	case strings.Contains(out, "ACCESS:"), strings.Contains(out, "RES:Denied"):
		return errors.New(T("Windows refuse : Paramètres › Confidentialité et sécurité › Radios, autoriser les applis à contrôler les radios"))
	case strings.Contains(out, "RES:Allowed"):
		return nil
	}
	return fmt.Errorf(T("réponse inattendue de Windows : %s"), out)
}

func (p *winPlatform) SetWifiRadio(on bool) error { return p.setRadio("WiFi", on) }

// ---------------------------------------------------------------------------
// Langue du clavier.

func (p *winPlatform) KeyboardLayouts() ([]KbLayout, string, error) {
	n, _, _ := pGetKeyboardLayoutList.Call(0, 0)
	if n == 0 {
		return nil, "", errors.New(T("aucune langue de clavier"))
	}
	hkls := make([]uintptr, n)
	n, _, _ = pGetKeyboardLayoutList.Call(n, uintptr(unsafe.Pointer(&hkls[0])))
	hkls = hkls[:n]
	langs := map[uint16]int{}
	for _, h := range hkls {
		langs[uint16(h)]++
	}
	var out []KbLayout
	for _, h := range hkls {
		lang := uint16(h)
		loc := localeName(lang)
		short := strings.ToUpper(strings.SplitN(loc, "-", 2)[0])
		name := nativeLanguage(loc)
		if langs[lang] > 1 { // deux claviers pour la même langue (AZERTY, BÉPO…)
			short += fmt.Sprintf("%d", len(out)+1)
			name += fmt.Sprintf(" (%X)", uint32(h)>>16)
		}
		if short == "" {
			short = fmt.Sprintf("%04X", lang)
		}
		out = append(out, KbLayout{ID: fmt.Sprintf("%X", uint64(h)), Name: name, Short: short})
	}
	fg, _, _ := pGetForegroundWindow.Call()
	tid, _, _ := pGetWindowThreadProcessId.Call(fg, 0)
	cur, _, _ := pGetKeyboardLayout.Call(tid)
	return out, fmt.Sprintf("%X", uint64(cur)), nil
}

func localeName(lang uint16) string {
	buf := make([]uint16, 85)
	if r, _, _ := pLCIDToLocaleName.Call(uintptr(lang), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func nativeLanguage(loc string) string {
	buf := make([]uint16, 128)
	l := utf16p(loc)
	r, _, _ := pGetLocaleInfoEx.Call(uintptr(unsafe.Pointer(l)), 0x04 /* LOCALE_SNATIVELANGUAGENAME */, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(l)
	name := syscall.UTF16ToString(buf)
	if r == 0 || name == "" {
		return loc
	}
	rs := []rune(name)
	rs[0] = unicode.ToUpper(rs[0])
	return string(rs)
}

func (p *winPlatform) SetKeyboardLayout(id string) error {
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(id), "0x"), 16, 64)
	if err != nil {
		return fmt.Errorf(T("langue de clavier inconnue « %s »"), id)
	}
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		fg = 0xFFFF // toutes les fenêtres
	}
	// WM_INPUTLANGCHANGEREQUEST : la fenêtre active change de langue
	// (et, par défaut sous Windows 10/11, toutes les autres avec elle).
	if r, _, e := pPostMessageW.Call(fg, 0x0050, 0, uintptr(v)); r == 0 {
		return fmt.Errorf(T("changement de langue refusé : %v"), e)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Thème

func (p *winPlatform) ThemeLight() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true, nil
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true, nil
	}
	return v == 1, nil
}

var errAsyncTimeout = errors.New("opération WinRT inachevée")

// asyncState : où en est l'opération, sans attendre (nil : terminée).
func asyncState(op uintptr) error {
	var info uintptr
	if r, _, _ := syscall.SyscallN(vtbl(op, 0), op, uintptr(unsafe.Pointer(&iidIAsyncInfo)), uintptr(unsafe.Pointer(&info))); r != 0 || info == 0 {
		return errors.New("IAsyncInfo")
	}
	defer comRelease(info)
	var st int32
	syscall.SyscallN(vtbl(info, 7), info, uintptr(unsafe.Pointer(&st))) // get_Status
	switch st {
	case 0:
		return errAsyncTimeout
	case 1:
		return nil
	}
	return errors.New("opération WinRT refusée")
}

// awaitAsync attend la fin d'une opération WinRT (3 secondes au plus).
func awaitAsync(op uintptr) error {
	var info uintptr
	if r, _, _ := syscall.SyscallN(vtbl(op, 0), op, uintptr(unsafe.Pointer(&iidIAsyncInfo)), uintptr(unsafe.Pointer(&info))); r != 0 || info == 0 {
		return errors.New("IAsyncInfo")
	}
	defer comRelease(info)
	deadline := time.Now().Add(3 * time.Second)
	for {
		var st int32
		syscall.SyscallN(vtbl(info, 7), info, uintptr(unsafe.Pointer(&st))) // get_Status
		if st == 1 {
			return nil
		}
		if st != 0 || time.Now().After(deadline) {
			if st == 0 {
				return errAsyncTimeout
			}
			return errors.New("opération WinRT refusée")
		}
		pumpMessages()
		time.Sleep(10 * time.Millisecond)
	}
}

// pumpMessages traite les messages en attente du fil : quand il est déjà en
// mode « appartement à thread unique » (COM initialisé ainsi avant nous), les
// opérations WinRT n'aboutissent qu'à cette condition (pochette d'un morceau).
func pumpMessages() {
	var m msgT
	for i := 0; i < 50; i++ {
		if r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 { // PM_REMOVE
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

var pWindowsGetStringRawBuffer = combase.NewProc("WindowsGetStringRawBuffer")

// hstring lit puis libère une chaîne WinRT.
func hstring(h uintptr) string {
	if h == 0 {
		return ""
	}
	defer pWindowsDeleteString.Call(h)
	var n uint32
	p, _, _ := syscall.SyscallN(pWindowsGetStringRawBuffer.Addr(), h, uintptr(unsafe.Pointer(&n)))
	if p == 0 || n == 0 || n > 4096 {
		return ""
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = uint16(peek32(p+uintptr(i)*2) & 0xFFFF)
	}
	return syscall.UTF16ToString(u)
}
