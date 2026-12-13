//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Wi-Fi par l'API de Windows (wlanapi.dll) plutôt qu'en lançant netsh.exe :
// pas de processus à chaque lecture (le widget Réseau interroge souvent), et
// moins de ressemblance avec les programmes qui fouillent les réseaux Wi-Fi.
// netsh reste le repli si l'API est absente ou ne répond pas.

var (
	pWlanGetProfile    = wlanapi.NewProc("WlanGetProfile")
	errWlanUnavailable = errors.New("API Wi-Fi indisponible")
)

const (
	wlanIfaceInfoSize   = 532 // GUID (16) + description (256 WCHAR) + état (4)
	wlanStateConnected  = 1
	wlanOpcodeCurrent   = 7 // wlan_intf_opcode_current_connection
	wlanPlaintextKey    = 4 // WLAN_PROFILE_GET_PLAINTEXT_KEY
	wlanAttrSSIDOffset  = 520
	wlanAttrMinimumSize = wlanAttrSSIDOffset + 4 + 32
)

func copyMem(src uintptr, n int) []byte {
	if src == 0 || n <= 0 {
		return nil
	}
	buf := make([]byte, n)
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), src, uintptr(n))
	return buf
}

// wlanSession ouvre l'API, liste les cartes Wi-Fi et appelle fn pour chacune
// (GUID, connectée ou non) jusqu'à ce que fn renvoie true.
func wlanSession(fn func(h uintptr, guid []byte, connected bool) bool) error {
	if err := wlanapi.Load(); err != nil {
		return errWlanUnavailable
	}
	if pWlanOpenHandle.Find() != nil || pWlanEnumInterfaces.Find() != nil {
		return errWlanUnavailable
	}
	var ver uint32
	var h uintptr
	if r, _, _ := pWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&ver)), uintptr(unsafe.Pointer(&h))); r != 0 {
		return syscall.Errno(r) // service WLAN arrêté : PC sans Wi-Fi
	}
	defer pWlanCloseHandle.Call(h, 0)
	var list uintptr
	if r, _, _ := pWlanEnumInterfaces.Call(h, 0, uintptr(unsafe.Pointer(&list))); r != 0 {
		return syscall.Errno(r)
	}
	defer pWlanFreeMemory.Call(list)
	head := copyMem(list, 8)
	n := int(binary.LittleEndian.Uint32(head))
	if n <= 0 {
		return nil
	}
	if n > 16 {
		n = 16
	}
	all := copyMem(list, 8+n*wlanIfaceInfoSize)
	for i := 0; i < n; i++ {
		item := all[8+i*wlanIfaceInfoSize : 8+(i+1)*wlanIfaceInfoSize]
		guid := append([]byte(nil), item[:16]...)
		state := binary.LittleEndian.Uint32(item[528:])
		if fn(h, guid, state == wlanStateConnected) {
			return nil
		}
	}
	return nil
}

// wlanSSID : nom du réseau connecté par l'API ; ok=false si l'API manque ou
// n'a pas su répondre (l'appelant passe alors par netsh).
func wlanSSID() (string, bool) {
	ssid := ""
	failed := false
	err := wlanSession(func(h uintptr, guid []byte, connected bool) bool {
		if !connected {
			return false
		}
		var size uint32
		var data uintptr
		var vt uint32
		r, _, _ := pWlanQueryInterface.Call(h, uintptr(unsafe.Pointer(&guid[0])), wlanOpcodeCurrent, 0,
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&vt)))
		if r != 0 || data == 0 {
			failed = true
			return false
		}
		defer pWlanFreeMemory.Call(data)
		if size < wlanAttrMinimumSize {
			failed = true
			return false
		}
		b := copyMem(data, wlanAttrMinimumSize)
		l := int(binary.LittleEndian.Uint32(b[wlanAttrSSIDOffset:]))
		if l <= 0 || l > 32 {
			failed = true
			return false
		}
		ssid = strings.ToValidUTF8(string(b[wlanAttrSSIDOffset+4:wlanAttrSSIDOffset+4+l]), "?")
		return true
	})
	switch {
	case err == errWlanUnavailable:
		return "", false
	case err != nil:
		return "", true // service Wi-Fi arrêté : pas de Wi-Fi sur ce PC
	case ssid == "" && failed:
		return "", false
	}
	return ssid, true
}

var (
	wlanKeyMaterial = regexp.MustCompile(`(?s)<keyMaterial>(.*?)</keyMaterial>`)
	wlanProtected   = regexp.MustCompile(`(?s)<protected>\s*true\s*</protected>`)
)

// wlanPassword : clé enregistrée pour ce profil, en clair si Windows l'accorde
// ("" sinon : l'appelant se replie sur netsh).
func wlanPassword(profile string) string {
	if pWlanGetProfile.Find() != nil {
		return ""
	}
	name, err := syscall.UTF16PtrFromString(profile)
	if err != nil {
		return ""
	}
	key := ""
	_ = wlanSession(func(h uintptr, guid []byte, _ bool) bool {
		var xml uintptr
		flags := uint32(wlanPlaintextKey)
		var access uint32
		r, _, _ := pWlanGetProfile.Call(h, uintptr(unsafe.Pointer(&guid[0])), uintptr(unsafe.Pointer(name)), 0,
			uintptr(unsafe.Pointer(&xml)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&access)))
		if r != 0 || xml == 0 {
			return false
		}
		defer pWlanFreeMemory.Call(xml)
		doc := readWideString(xml, 1<<16)
		if wlanProtected.MatchString(doc) {
			return false // clé chiffrée : pas lisible sans droits supplémentaires
		}
		if m := wlanKeyMaterial.FindStringSubmatch(doc); m != nil {
			key = strings.TrimSpace(m[1])
			return key != ""
		}
		return true // profil ouvert, sans mot de passe
	})
	return key
}

// readWideString lit une chaîne UTF-16 terminée par 0 (longueur mesurée par
// Windows, pour ne jamais lire au-delà), sans dépasser max caractères.
func readWideString(p uintptr, max int) string {
	n, _, _ := pLstrlenW.Call(p)
	if int(n) <= 0 {
		return ""
	}
	if int(n) > max {
		n = uintptr(max)
	}
	b := copyMem(p, int(n)*2)
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}
