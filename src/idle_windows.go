package main

import "unsafe"

var (
	pGetCurrentProcess        = kernel32.NewProc("GetCurrentProcess")
	pSetProcessWorkingSetSize = kernel32.NewProc("SetProcessWorkingSetSize")
	pK32GetProcessMemoryInfo  = kernel32.NewProc("K32GetProcessMemoryInfo")
)

// trimWorkingSet : Windows reprend les pages que Declic n'utilise plus.
func trimWorkingSet() {
	h, _, _ := pGetCurrentProcess.Call()
	pSetProcessWorkingSetSize.Call(h, ^uintptr(0), ^uintptr(0))
}

// committedMemory : mémoire engagée par le processus (octets), 0 si inconnue.
func committedMemory() uint64 {
	var pmc struct {
		cb, pageFaults                     uint32
		peakWS, ws                         uintptr
		peakPaged, paged, peakNonPaged, np uintptr
		pagefile, peakPagefile             uintptr
	}
	pmc.cb = uint32(unsafe.Sizeof(pmc))
	h, _, _ := pGetCurrentProcess.Call()
	if r, _, _ := pK32GetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.cb)); r == 0 {
		return 0
	}
	return uint64(pmc.pagefile)
}
