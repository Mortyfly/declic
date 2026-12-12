package main

import (
	"fmt"
	"strings"
)

// Codes de touches virtuelles Windows (VK_*).
var vkNames = map[string]uint16{
	"ctrl": 0x11, "control": 0x11, "ctl": 0x11,
	"shift": 0x10, "maj": 0x10,
	"alt": 0x12,
	"win": 0x5B, "windows": 0x5B, "cmd": 0x5B,
	"enter": 0x0D, "entree": 0x0D, "return": 0x0D,
	"esc": 0x1B, "escape": 0x1B, "echap": 0x1B,
	"space": 0x20, "espace": 0x20,
	"tab": 0x09, "backspace": 0x08, "delete": 0x2E, "suppr": 0x2E, "del": 0x2E,
	"insert": 0x2D, "home": 0x24, "end": 0x23, "pageup": 0x21, "pagedown": 0x22,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
	"gauche": 0x25, "haut": 0x26, "droite": 0x27, "bas": 0x28,
	"printscreen": 0x2C, "impr": 0x2C, "pause": 0x13,
	"playpause": 0xB3, "next": 0xB0, "prev": 0xB1, "stop": 0xB2,
	"mute": 0xAD, "volup": 0xAF, "voldown": 0xAE,
	"plus": 0xBB, "minus": 0xBD, "comma": 0xBC, "period": 0xBE,
	"numpad0": 0x60, "numpad1": 0x61, "numpad2": 0x62, "numpad3": 0x63, "numpad4": 0x64,
	"numpad5": 0x65, "numpad6": 0x66, "numpad7": 0x67, "numpad8": 0x68, "numpad9": 0x69,
}

// Touches « étendues » (flag KEYEVENTF_EXTENDEDKEY nécessaire).
var vkExtended = map[uint16]bool{
	0x5B: true, 0x2E: true, 0x2D: true, 0x24: true, 0x23: true, 0x21: true, 0x22: true,
	0x25: true, 0x26: true, 0x27: true, 0x28: true,
	0xB3: true, 0xB0: true, 0xB1: true, 0xB2: true, 0xAD: true, 0xAF: true, 0xAE: true,
}

func keyCode(name string) (uint16, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if v, ok := vkNames[n]; ok {
		return v, nil
	}
	if len(n) == 1 {
		c := n[0]
		if c >= 'a' && c <= 'z' {
			return uint16(c - 'a' + 'A'), nil
		}
		if c >= '0' && c <= '9' {
			return uint16(c), nil
		}
	}
	if len(n) >= 2 && n[0] == 'f' {
		var f int
		if _, err := fmt.Sscanf(n[1:], "%d", &f); err == nil && f >= 1 && f <= 24 {
			return uint16(0x70 + f - 1), nil
		}
	}
	return 0, fmt.Errorf("touche inconnue « %s »", name)
}

func parseCombo(combo string) ([]uint16, error) {
	parts := strings.Split(strings.ReplaceAll(combo, " ", ""), "+")
	var out []uint16
	for _, p := range parts {
		if p == "" {
			continue
		}
		k, err := keyCode(p)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("combinaison vide")
	}
	return out, nil
}

func validateCombo(c string) error { _, err := parseCombo(c); return err }

// Modificateurs pour RegisterHotKey.
const (
	modAlt      = 0x1
	modCtrl     = 0x2
	modShift    = 0x4
	modWin      = 0x8
	modNoRepeat = 0x4000
)

// parseHotkey découpe « ctrl+alt+k » en modificateurs + touche.
func parseHotkey(h string) (mods uint32, vk uint16, err error) {
	keys, err := parseCombo(h)
	if err != nil {
		return 0, 0, err
	}
	for _, k := range keys {
		switch k {
		case 0x11:
			mods |= modCtrl
		case 0x10:
			mods |= modShift
		case 0x12:
			mods |= modAlt
		case 0x5B:
			mods |= modWin
		default:
			if vk != 0 {
				return 0, 0, fmt.Errorf("une seule touche principale autorisée")
			}
			vk = k
		}
	}
	if vk == 0 {
		return 0, 0, fmt.Errorf("il manque la touche principale")
	}
	return mods | modNoRepeat, vk, nil
}
