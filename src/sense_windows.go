//go:build windows

package main

import (
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	setupapi = syscall.NewLazyDLL("setupapi.dll")
	bthapi   = syscall.NewLazyDLL("BluetoothApis.dll")

	pSetupDiGetClassDevsW              = setupapi.NewProc("SetupDiGetClassDevsW")
	pSetupDiEnumDeviceInfo             = setupapi.NewProc("SetupDiEnumDeviceInfo")
	pSetupDiGetDeviceRegistryPropertyW = setupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	pSetupDiDestroyDeviceInfoList      = setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	pBluetoothFindFirstDevice          = bthapi.NewProc("BluetoothFindFirstDevice")
	pBluetoothFindNextDevice           = bthapi.NewProc("BluetoothFindNextDevice")
	pBluetoothFindDeviceClose          = bthapi.NewProc("BluetoothFindDeviceClose")
	pOpenInputDesktop                  = user32.NewProc("OpenInputDesktop")
	pCloseDesktop                      = user32.NewProc("CloseDesktop")
	pGetLastInputInfo                  = user32.NewProc("GetLastInputInfo")
	pGetTickCount                      = kernel32.NewProc("GetTickCount")
)

// Sense : alimentation, verrouillage, inactivité, écrans. Appels très légers.
func (p *winPlatform) Sense() SenseState {
	st := SenseState{AC: -1, Battery: -1}
	var ps systemPowerStatus
	if r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 {
		if ps.ACLineStatus <= 1 {
			st.AC = int(ps.ACLineStatus)
		}
		if ps.BatteryFlag != 128 && ps.BatteryFlag != 255 && ps.BatteryLifePercent <= 100 {
			st.Battery = int(ps.BatteryLifePercent)
		}
	}
	// Session verrouillée : le bureau de saisie n'est plus accessible.
	if h, _, _ := pOpenInputDesktop.Call(0, 0, 0x0100); h == 0 {
		st.Locked = true
	} else {
		pCloseDesktop.Call(h)
	}
	var li struct{ Size, Time uint32 }
	li.Size = 8
	if r, _, _ := pGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li))); r != 0 {
		now, _, _ := pGetTickCount.Call()
		st.IdleSec = int((uint32(now) - li.Time) / 1000)
	}
	n, _, _ := pGetSystemMetrics.Call(80) // SM_CMONITORS
	st.Monitors = int(n)
	return st
}

type spDevinfoData struct {
	Size      uint32
	ClassGUID [16]byte
	DevInst   uint32
	Reserved  uintptr
}

type btSearchParams struct {
	Size                                                                       uint32
	ReturnAuthenticated, ReturnRemembered, ReturnUnknown, ReturnConnected, Inq int32
	TimeoutMultiplier                                                          uint8
	_                                                                          [7]byte
	Radio                                                                      uintptr
}

type btDeviceInfo struct {
	Size                                 uint32
	_                                    uint32
	Address                              uint64
	ClassOfDevice                        uint32
	Connected, Remembered, Authenticated int32
	LastSeen, LastUsed                   [16]byte
	Name                                 [248]uint16
}

// Devices : appareils présents (Gestionnaire de périphériques) et appareils
// Bluetooth connectés (casques, enceintes, manettes…).
func (p *winPlatform) Devices() []string {
	// Un nom par appareil, doublons compris : deux appareils au même nom
	// générique (« Périphérique audio USB ») restent deux, pour qu'un nouveau
	// branchement se voie même si son nom existe déjà.
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	if pSetupDiGetClassDevsW.Find() == nil {
		h, _, _ := pSetupDiGetClassDevsW.Call(0, 0, 0, 0x2|0x4) // DIGCF_PRESENT | DIGCF_ALLCLASSES
		if h != 0 && h != ^uintptr(0) {
			buf := make([]uint16, 512)
			for i := uint32(0); i < 4000; i++ {
				var d spDevinfoData
				d.Size = uint32(unsafe.Sizeof(d))
				if r, _, _ := pSetupDiEnumDeviceInfo.Call(h, uintptr(i), uintptr(unsafe.Pointer(&d))); r == 0 {
					break
				}
				for _, prop := range []uintptr{0x0C, 0x00} { // SPDRP_FRIENDLYNAME, SPDRP_DEVICEDESC
					var typ, need uint32
					if r, _, _ := pSetupDiGetDeviceRegistryPropertyW.Call(h, uintptr(unsafe.Pointer(&d)), prop, uintptr(unsafe.Pointer(&typ)),
						uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2), uintptr(unsafe.Pointer(&need))); r != 0 {
						add(syscall.UTF16ToString(buf))
						break
					}
				}
			}
			pSetupDiDestroyDeviceInfoList.Call(h)
		}
	}
	if pBluetoothFindFirstDevice.Find() == nil {
		sp := btSearchParams{ReturnAuthenticated: 1, ReturnRemembered: 1, ReturnConnected: 1}
		sp.Size = uint32(unsafe.Sizeof(sp))
		var di btDeviceInfo
		di.Size = uint32(unsafe.Sizeof(di))
		f, _, _ := pBluetoothFindFirstDevice.Call(uintptr(unsafe.Pointer(&sp)), uintptr(unsafe.Pointer(&di)))
		if f != 0 {
			for {
				if di.Connected != 0 {
					add("Bluetooth : " + syscall.UTF16ToString(di.Name[:]))
				}
				di = btDeviceInfo{}
				di.Size = uint32(unsafe.Sizeof(di))
				if r, _, _ := pBluetoothFindNextDevice.Call(f, uintptr(unsafe.Pointer(&di))); r == 0 {
					break
				}
			}
			pBluetoothFindDeviceClose.Call(f)
		}
	}
	sort.Strings(out)
	return out
}

var ssidLine = regexp.MustCompile(`(?m)^\s*SSID\s*:\s*(.+?)\s*$`)

// WifiSSID : nom du réseau Wi-Fi connecté ("" si aucun).
func (p *winPlatform) WifiSSID() string {
	if ssid, ok := wlanSSID(); ok {
		return ssid
	}
	cmd := p.hidden("netsh.exe", "wlan", "show", "interfaces")
	done := make(chan []byte, 1)
	go func() { b, _ := cmd.Output(); done <- b }()
	select {
	case b := <-done:
		if m := ssidLine.FindSubmatch(b); m != nil {
			return decodeOEM(m[1])
		}
	case <-time.After(8 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
	return ""
}

// decodeOEM : netsh écrit dans la page de code de la console (850 en France).
func decodeOEM(b []byte) string {
	s := string(b)
	if strings.ToValidUTF8(s, "") == s {
		return s
	}
	cp850 := []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜø£Ø×ƒáíóúñÑªº¿®¬½¼¡«»░▒▓│┤ÁÂÀ©╣║╗╝¢¥┐└┴┬├─┼ãÃ╚╔╩╦╠═╬¤ðÐÊËÈıÍÎÏ┘┌█▄¦Ì▀ÓßÔÒõÕµþÞÚÛÙýÝ¯´­±‗¾¶§÷¸°¨·¹³²■ ")
	var sb strings.Builder
	for _, c := range b {
		if c < 128 {
			sb.WriteByte(c)
		} else {
			sb.WriteRune(cp850[c-128])
		}
	}
	return sb.String()
}
