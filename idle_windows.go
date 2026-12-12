package main

var (
	pGetCurrentProcess        = kernel32.NewProc("GetCurrentProcess")
	pSetProcessWorkingSetSize = kernel32.NewProc("SetProcessWorkingSetSize")
)

// trimWorkingSet : Windows reprend les pages que Déclic n'utilise plus.
func trimWorkingSet() {
	h, _, _ := pGetCurrentProcess.Call()
	pSetProcessWorkingSetSize.Call(h, ^uintptr(0), ^uintptr(0))
}
