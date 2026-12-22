package main

import (
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// topApps : les applis qui demandent le plus au PC, entre deux relevés.
var appLoads struct {
	sync.Mutex
	at    time.Time
	spent map[uint32]int64 // temps processeur par processus (100 ns)
	last  []AppLoad
}

type processMemory struct {
	cb, pageFaults                     uint32
	peakWS, ws                         uintptr
	peakPaged, paged, peakNonPaged, np uintptr
	pagefile, peakPagefile             uintptr
}

func topApps() []AppLoad {
	st := &appLoads
	st.Lock()
	defer st.Unlock()
	now := time.Now()
	dt := now.Sub(st.at)
	if dt < 1200*time.Millisecond {
		return st.last
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return st.last
	}
	defer syscall.CloseHandle(snap)
	spent, byName := map[uint32]int64{}, map[string]*AppLoad{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue // processus protégés de Windows
		}
		var c, x, k, u windows.Filetime
		if windows.GetProcessTimes(h, &c, &x, &k, &u) == nil {
			spent[e.ProcessID] = int64(k.HighDateTime)<<32 | int64(k.LowDateTime)
			spent[e.ProcessID] += int64(u.HighDateTime)<<32 | int64(u.LowDateTime)
		}
		var mem processMemory
		mem.cb = uint32(unsafe.Sizeof(mem))
		pK32GetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&mem)), uintptr(mem.cb))
		windows.CloseHandle(h)
		name := strings.TrimSuffix(strings.TrimSuffix(syscall.UTF16ToString(e.ExeFile[:]), ".exe"), ".EXE")
		a := byName[strings.ToLower(name)]
		if a == nil {
			a = &AppLoad{Name: name}
			byName[strings.ToLower(name)] = a
		}
		a.MB += int(mem.ws >> 20)
		if old, ok := st.spent[e.ProcessID]; ok && dt < time.Minute {
			a.CPU += float64(spent[e.ProcessID]-old) / float64(dt.Nanoseconds()/100) / float64(runtime.NumCPU()) * 100
		}
	}
	out := make([]AppLoad, 0, len(byName))
	for _, a := range byName {
		a.CPU = math.Round(max(0, a.CPU)*10) / 10
		if a.MB > 0 {
			out = append(out, *a)
		}
	}
	// Processeur d'abord, mémoire ensuite : 1 % vaut 400 Mo.
	weight := func(a AppLoad) float64 { return a.CPU + float64(a.MB)/400 }
	sort.Slice(out, func(i, j int) bool { return weight(out[i]) > weight(out[j]) })
	st.at, st.spent, st.last = now, spent, out[:min(len(out), 8)]
	return st.last
}
