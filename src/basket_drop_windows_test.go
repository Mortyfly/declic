package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Un vrai fichier de l'Explorateur (IDataObject), déposé sur l'objet que
// Windows appelle, sans bouger la souris de personne.
func TestBasketDropFile(t *testing.T) {
	// OLE ne vaut que pour le fil qui l'initialise : y rester, comme l'appli.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pOleInitialize.Call(0)
	p := filepath.Join(t.TempDir(), "été à la plage.png")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var pidl, data uintptr
	parse := shell32.NewProc("SHParseDisplayName")
	if hr, _, _ := parse.Call(ptr(utf16p(p)), 0, uintptr(unsafe.Pointer(&pidl)), 0, 0); hr != 0 {
		t.Skipf("SHParseDisplayName : 0x%X", hr)
	}
	iid := parseGUID("{0000010E-0000-0000-C000-000000000046}") // IDataObject
	var folder, last uintptr
	iidFolder := parseGUID("{000214E6-0000-0000-C000-000000000046}") // IShellFolder
	if hr, _, _ := shell32.NewProc("SHBindToParent").Call(pidl, uintptr(unsafe.Pointer(&iidFolder)), uintptr(unsafe.Pointer(&folder)), uintptr(unsafe.Pointer(&last))); hr != 0 {
		t.Skipf("SHBindToParent : 0x%X", hr)
	}
	if hr := comCall(folder, 10, 0, 1, uintptr(unsafe.Pointer(&last)), uintptr(unsafe.Pointer(&iid)), 0, uintptr(unsafe.Pointer(&data))); hr != 0 { // GetUIObjectOf
		t.Skipf("GetUIObjectOf : 0x%X", hr)
	}
	got, over := make(chan []string, 1), []bool{}
	bt.mu.Lock()
	bt.drop = BasketDrop{Files: func(f []string) { got <- f }}
	bt.onOver = func(on bool) { over = append(over, on) }
	bt.mu.Unlock()
	defer func() {
		bt.mu.Lock()
		bt.drop, bt.onOver = BasketDrop{}, nil
		bt.mu.Unlock()
	}()
	target, effect := basketTarget(), uint32(7)
	comCall(target, 3, data, 1, 0, uintptr(unsafe.Pointer(&effect))) // DragEnter
	if effect != 1 {
		t.Errorf("effet annoncé : %d", effect)
	}
	effect = 7
	comCall(target, 6, data, 0, 0, uintptr(unsafe.Pointer(&effect))) // Drop
	select {
	case f := <-got:
		if len(f) != 1 || filepath.Base(f[0]) != filepath.Base(p) {
			t.Errorf("fichiers reçus : %q", f)
		}
	case <-time.After(3 * time.Second):
		t.Error("aucun fichier reçu")
	}
	if len(over) != 2 || !over[0] || over[1] {
		t.Errorf("survol : %v", over)
	}
}
