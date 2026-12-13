package main

import (
	"encoding/binary"
	"os"
	"strings"
	"unicode/utf16"
)

// lnkTarget lit la cible d'un raccourci Windows (.lnk) sans passer par le
// système (format MS-SHLLINK) : chemin local, ou variable d'environnement
// (« %ProgramFiles%\… »). "" si la cible n'est pas un fichier (raccourci
// « publié » d'un installeur, appli du Store…).
func lnkTarget(path string) string {
	t, _ := lnkInfo(path)
	return t
}

// lnkInfo : la cible et l'icône (« chemin » sans l'indice ,N) d'un raccourci.
func lnkInfo(path string) (target, icon string) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 1<<20 {
		return "", ""
	}
	return parseLnkFull(b)
}

func parseLnk(b []byte) string {
	t, _ := parseLnkFull(b)
	return t
}

func parseLnkFull(b []byte) (string, string) {
	if len(b) < 0x4C || binary.LittleEndian.Uint32(b) != 0x4C {
		return "", ""
	}
	u32 := func(o int) uint32 {
		if o < 0 || o+4 > len(b) {
			return 0
		}
		return binary.LittleEndian.Uint32(b[o:])
	}
	u16 := func(o int) int {
		if o < 0 || o+2 > len(b) {
			return 0
		}
		return int(binary.LittleEndian.Uint16(b[o:]))
	}
	flags := u32(0x14)
	pos := 0x4C
	if flags&0x1 != 0 { // HasLinkTargetIDList
		pos += 2 + u16(pos)
	}
	target := ""
	if flags&0x2 != 0 && pos+0x1C <= len(b) { // HasLinkInfo
		li := pos
		size := int(u32(li))
		hdr := int(u32(li + 4))
		liFlags := u32(li + 8)
		if liFlags&1 != 0 {
			base, suffix := "", ""
			if hdr >= 0x24 {
				if o := int(u32(li + 0x1C)); o > 0 {
					base = utf16z(b, li+o)
				}
				if o := int(u32(li + 0x20)); o > 0 {
					suffix = utf16z(b, li+o)
				}
			}
			if base == "" {
				base = ansiz(b, li+int(u32(li+0x10)))
				suffix = ansiz(b, li+int(u32(li+0x18)))
			}
			target = base + suffix
		}
		pos += size
	}
	// Les chaînes (nom, chemin relatif, dossier, arguments, icône) : on garde l'icône.
	unicode := flags&0x80 != 0
	icon := ""
	for _, f := range []uint32{0x4, 0x8, 0x10, 0x20, 0x40} {
		if flags&f != 0 {
			n := u16(pos)
			if f == 0x40 && pos+2+2*n <= len(b) {
				if unicode {
					u := make([]uint16, n)
					for i := range u {
						u[i] = binary.LittleEndian.Uint16(b[pos+2+2*i:])
					}
					icon = string(utf16.Decode(u))
				} else if pos+2+n <= len(b) {
					icon = ansiz(append(append([]byte{}, b[pos+2:pos+2+n]...), 0), 0)
				}
			}
			if unicode {
				pos += 2 + 2*n
			} else {
				pos += 2 + n
			}
		}
	}
	// Blocs supplémentaires : cible ou icône avec variable d'environnement.
	for pos+8 <= len(b) {
		size := int(u32(pos))
		if size < 8 {
			break
		}
		sig := u32(pos + 4)
		if (sig == 0xA0000001 || sig == 0xA0000007) && pos+size <= len(b) && size >= 8+260+520 {
			v := utf16z(b[:pos+8+260+520], pos+8+260)
			if v == "" {
				v = ansiz(b[:pos+8+260], pos+8)
			}
			if sig == 0xA0000001 && target == "" {
				target = v
			} else if sig == 0xA0000007 && v != "" {
				icon = v
			}
		}
		pos += size
	}
	// « C:\…\appli.exe,0 » → le fichier seul.
	if i := strings.LastIndexByte(icon, ','); i > 0 && !strings.ContainsAny(icon[i:], `\/`) {
		icon = icon[:i]
	}
	return target, strings.Trim(icon, `"`)
}

func utf16z(b []byte, o int) string {
	if o < 0 || o >= len(b) {
		return ""
	}
	var u []uint16
	for i := o; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

func ansiz(b []byte, o int) string {
	if o < 0 || o >= len(b) {
		return ""
	}
	var sb strings.Builder
	for i := o; i < len(b) && b[i] != 0; i++ {
		sb.WriteRune(rune(b[i])) // Latin-1 : suffisant pour un chemin
	}
	return sb.String()
}
