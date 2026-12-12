package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var pAssocQueryStringW = syscall.NewLazyDLL("shlwapi.dll").NewProc("AssocQueryStringW")

// ExeForExt : le programme qui ouvre ce type de fichier (AssocQueryString).
func (p *winPlatform) ExeForExt(ext string) string {
	ext = strings.ToLower(ext)
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	extMu.Lock()
	if v, ok := extCache[ext]; ok {
		extMu.Unlock()
		return v
	}
	extMu.Unlock()
	in, err := syscall.UTF16PtrFromString(ext)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	const assocstrExecutable = 2
	r, _, _ := pAssocQueryStringW.Call(0, assocstrExecutable, uintptr(unsafe.Pointer(in)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	out := ""
	if r == 0 {
		out = syscall.UTF16ToString(buf)
	}
	extMu.Lock()
	extCache[ext] = out
	extMu.Unlock()
	return out
}

var (
	extMu    sync.Mutex
	extCache = map[string]string{}
)

// RecentFiles : le dossier « Récent » de Windows, et les listes d'Office.
func (p *winPlatform) RecentFiles() []RecentFile {
	var out []RecentFile
	dir := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Recent`)
	if entries, err := os.ReadDir(dir); err == nil {
		type lnk struct {
			path string
			at   time.Time
		}
		var list []lnk
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".lnk") {
				continue
			}
			if info, err := e.Info(); err == nil {
				list = append(list, lnk{filepath.Join(dir, e.Name()), info.ModTime()})
			}
		}
		sort.Slice(list, func(i, j int) bool { return list[i].at.After(list[j].at) })
		if len(list) > 300 {
			list = list[:300]
		}
		for _, l := range list {
			if t := expandWinEnv(lnkTarget(l.path)); t != "" {
				out = append(out, RecentFile{Path: t, At: l.at})
			}
		}
	}
	return append(out, officeMRU()...)
}

var mruItem = regexp.MustCompile(`^\[F[0-9A-Fa-f]+\]\[T([0-9A-Fa-f]+)\](?:\[O[0-9A-Fa-f]+\])?\*(.+)$`)

// officeMRU : « Fichiers récents » de Word, Excel et PowerPoint.
func officeMRU() []RecentFile {
	apps := map[string]string{"Word": "winword.exe", "Excel": "excel.exe", "PowerPoint": "powerpnt.exe"}
	var out []RecentFile
	for _, ver := range []string{"16.0", "15.0"} {
		for name, exe := range apps {
			base := `Software\Microsoft\Office\` + ver + `\` + name
			var keys []string
			keys = append(keys, base+`\File MRU`)
			if k, err := registry.OpenKey(registry.CURRENT_USER, base+`\User MRU`, registry.ENUMERATE_SUB_KEYS); err == nil {
				subs, _ := k.ReadSubKeyNames(-1)
				k.Close()
				for _, s := range subs {
					keys = append(keys, base+`\User MRU\`+s+`\File MRU`)
				}
			}
			for _, kp := range keys {
				k, err := registry.OpenKey(registry.CURRENT_USER, kp, registry.QUERY_VALUE)
				if err != nil {
					continue
				}
				names, _ := k.ReadValueNames(-1)
				for _, n := range names {
					if !strings.HasPrefix(n, "Item ") || strings.HasPrefix(n, "Item Metadata") {
						continue
					}
					v, _, err := k.GetStringValue(n)
					if err != nil {
						continue
					}
					m := mruItem.FindStringSubmatch(v)
					if m == nil || strings.HasPrefix(strings.ToLower(m[2]), "http") {
						continue
					}
					ft, _ := strconv.ParseUint(m[1], 16, 64)
					at := time.Time{}
					if ft > 116444736000000000 {
						at = time.Unix(0, int64(ft-116444736000000000)*100)
					}
					out = append(out, RecentFile{Path: m[2], At: at, App: exe})
				}
				k.Close()
			}
		}
	}
	return out
}
