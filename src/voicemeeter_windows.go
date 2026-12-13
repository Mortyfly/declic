//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var vm struct {
	sync.Mutex
	dll                        *syscall.LazyDLL
	login, logout, dirty, getF *syscall.LazyProc
	setP                       *syscall.LazyProc
	logged                     bool
}

func vmDLLPath() string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE} {
		for _, key := range []string{`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\VB:Voicemeeter {17359A74-1236-5467}`,
			`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\VB:Voicemeeter {17359A74-1236-5467}`} {
			if k, err := registry.OpenKey(root, key, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
				s, _, err := k.GetStringValue("UninstallString")
				k.Close()
				if err == nil && s != "" {
					p := filepath.Join(filepath.Dir(filepath.Clean(s)), "VoicemeeterRemote64.dll")
					if _, err := os.Stat(p); err == nil {
						return p
					}
				}
			}
		}
	}
	for _, d := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		p := filepath.Join(d, "VB", "Voicemeeter", "VoicemeeterRemote64.dll")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// vmLogin ouvre la liaison avec Voicemeeter (une fois).
func vmLogin() error {
	vm.Lock()
	defer vm.Unlock()
	if vm.logged {
		return nil
	}
	if vm.dll == nil {
		p := vmDLLPath()
		if p == "" {
			return errors.New(T("Voicemeeter n'est pas installé sur ce PC."))
		}
		vm.dll = syscall.NewLazyDLL(p)
		vm.login, vm.logout = vm.dll.NewProc("VBVMR_Login"), vm.dll.NewProc("VBVMR_Logout")
		vm.dirty, vm.getF = vm.dll.NewProc("VBVMR_IsParametersDirty"), vm.dll.NewProc("VBVMR_GetParameterFloat")
		vm.setP = vm.dll.NewProc("VBVMR_SetParameters")
		if err := vm.login.Find(); err != nil {
			vm.dll = nil
			return errors.New(T("bibliothèque de Voicemeeter illisible"))
		}
	}
	r, _, _ := vm.login.Call()
	switch int32(r) {
	case 0:
		vm.logged = true
		return nil
	case 1: // connecté, mais Voicemeeter n'est pas ouvert
		vm.logged = true
		return errors.New(T("Voicemeeter est fermé."))
	}
	return errors.New(T("Voicemeeter refuse la connexion."))
}

func vmLogout() {
	vm.Lock()
	defer vm.Unlock()
	if vm.logged && vm.logout != nil {
		vm.logout.Call()
	}
	vm.logged = false
}

func vmGet(name string) (float32, error) {
	vm.Lock()
	defer vm.Unlock()
	if !vm.logged {
		return 0, errors.New(T("Voicemeeter n'est pas relié."))
	}
	vm.dirty.Call()
	b, _ := syscall.BytePtrFromString(name)
	var v float32
	r, _, _ := vm.getF.Call(uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&v)))
	if int32(r) != 0 {
		return 0, errors.New(T("Voicemeeter est fermé."))
	}
	return v, nil
}

func vmSet(script string) error {
	vm.Lock()
	defer vm.Unlock()
	if !vm.logged {
		return errors.New(T("Voicemeeter n'est pas relié."))
	}
	b, _ := syscall.BytePtrFromString(script)
	r, _, _ := vm.setP.Call(uintptr(unsafe.Pointer(b)))
	if int32(r) < 0 {
		return errors.New(T("commande refusée par Voicemeeter"))
	}
	return nil
}
