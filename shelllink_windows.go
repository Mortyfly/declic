//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

// Création d'un raccourci .lnk directement par Windows (IShellLink), sans
// PowerShell : plus rapide, et ne dépend pas des règles qui bloquent parfois
// PowerShell ou WScript sur certains PC.

var (
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	clsidShellLink    = parseGUID("{00021401-0000-0000-C000-000000000046}")
	iidShellLinkW     = parseGUID("{000214F9-0000-0000-C000-000000000046}")
	iidPersistFile    = parseGUID("{0000010B-0000-0000-C000-000000000046}")
)

type lnkSpec struct {
	Path, Target, Args, Icon, Dir, Description string
}

func createShortcut(s lnkSpec) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, 2); r == 0 || r == 1 {
		defer pCoUninitialize.Call()
	}
	var sl uintptr
	if hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLinkW)), uintptr(unsafe.Pointer(&sl))); hr != 0 || sl == 0 {
		return fmt.Errorf("ShellLink indisponible (0x%X)", uint32(hr))
	}
	defer comRelease(sl)
	set := func(i int, v string, what string) error {
		if v == "" {
			return nil
		}
		b := utf16p(v)
		hr := comCall(sl, i, uintptr(unsafe.Pointer(b)))
		runtime.KeepAlive(b) // le texte doit vivre jusqu'à la fin de l'appel
		if hr != 0 {
			return fmt.Errorf("%s (0x%X)", what, uint32(hr))
		}
		return nil
	}
	if err := set(20, s.Target, "cible"); err != nil { // SetPath
		return err
	}
	if err := set(11, s.Args, "arguments"); err != nil { // SetArguments
		return err
	}
	if err := set(9, s.Dir, "dossier"); err != nil { // SetWorkingDirectory
		return err
	}
	if err := set(7, s.Description, "description"); err != nil { // SetDescription
		return err
	}
	if s.Icon != "" {
		b := utf16p(s.Icon)
		hr := comCall(sl, 17, uintptr(unsafe.Pointer(b)), 0) // SetIconLocation
		runtime.KeepAlive(b)
		if hr != 0 {
			return fmt.Errorf("icône (0x%X)", uint32(hr))
		}
	}
	pf := comQI(sl, &iidPersistFile)
	if pf == 0 {
		return errors.New("enregistrement impossible")
	}
	defer comRelease(pf)
	_ = os.MkdirAll(filepath.Dir(s.Path), 0o755)
	b := utf16p(s.Path)
	hr := comCall(pf, 6, uintptr(unsafe.Pointer(b)), 1) // IPersistFile::Save
	runtime.KeepAlive(b)
	if hr != 0 {
		return fmt.Errorf("enregistrement du raccourci %s (0x%X)", s.Path, uint32(hr))
	}
	return nil
}
