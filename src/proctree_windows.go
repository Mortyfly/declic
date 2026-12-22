//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"
)

// Arrêt d'une commande et de ce qu'elle a lancé (délai dépassé, raccourci
// arrêté). Les programmes qui ont une fenêtre à eux restent ouverts : un
// document non enregistré ne doit pas disparaître avec le script.

var (
	pidWinMu   sync.Mutex
	pidWinSeen map[uint32]bool
	pidWinCb   = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(h); v != 0 && windowClass(h) != "ConsoleWindowClass" {
			var pid uint32
			pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
			pidWinSeen[pid] = true
		}
		return 1
	})
)

// pidsWithWindow : les programmes qui montrent une fenêtre (hors console).
func pidsWithWindow() map[uint32]bool {
	pidWinMu.Lock()
	defer pidWinMu.Unlock()
	pidWinSeen = map[uint32]bool{}
	pEnumWindows.Call(pidWinCb, 0)
	return pidWinSeen
}

// processBorn : l'heure de lancement d'un programme (0 si inconnue).
func processBorn(pid uint32) int64 {
	h, err := syscall.OpenProcess(0x1000, false, pid) // PROCESS_QUERY_LIMITED_INFORMATION
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var c, x, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &x, &k, &u) != nil {
		return 0
	}
	return c.Nanoseconds()
}

// stopChildren arrête les descendants de root, sauf ceux qui ont une fenêtre
// (et ce qu'ils ont lancé eux-mêmes).
func stopChildren(root uint32) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(snap)
	children := map[uint32][]uint32{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		children[e.ParentProcessID] = append(children[e.ParentProcessID], e.ProcessID)
	}
	keep := pidsWithWindow()
	var stop func(parent uint32)
	stop = func(parent uint32) {
		born := processBorn(parent)
		kids := children[parent]
		delete(children, parent) // jamais deux fois, même si les numéros se croisent
		for _, pid := range kids {
			// Windows réutilise les numéros : un « enfant » plus vieux que son
			// parent est un autre programme.
			if pid == 0 || pid == parent || keep[pid] || processBorn(pid) < born {
				continue
			}
			stop(pid)
			if h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, pid); err == nil {
				_ = syscall.TerminateProcess(h, 1)
				syscall.CloseHandle(h)
			}
		}
	}
	stop(root)
}
