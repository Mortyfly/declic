//go:build windows

package main

import (
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	pdh                          = syscall.NewLazyDLL("pdh.dll")
	pPdhOpenQueryW               = pdh.NewProc("PdhOpenQueryW")
	pPdhAddEnglishCounterW       = pdh.NewProc("PdhAddEnglishCounterW")
	pPdhCollectQueryData         = pdh.NewProc("PdhCollectQueryData")
	pPdhGetFormattedCounterArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
)

type perfSampler struct {
	mu          sync.Mutex
	idle, total uint64
	gpuQuery    uintptr
	gpuCounter  uintptr
	gpuTried    bool
}

var perfState perfSampler

func cpuTimes() (idle, total uint64) {
	var i, k, u [2]uint32
	pGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	return fileTime(i), fileTime(k) + fileTime(u)
}

func (p *winPlatform) Perf() PerfInfo {
	st := &perfState
	st.mu.Lock()
	defer st.mu.Unlock()
	out := PerfInfo{CPU: -1, GPU: -1, Battery: -1}
	// Processeur : écart depuis la mesure précédente (ou sur 300 ms).
	idle, total := cpuTimes()
	if st.total == 0 || total-st.total < 100000 {
		time.Sleep(300 * time.Millisecond)
		st.idle, st.total = idle, total
		idle, total = cpuTimes()
	}
	if dt := total - st.total; dt > 0 {
		out.CPU = int(100 - (idle-st.idle)*100/dt)
	}
	st.idle, st.total = idle, total
	// Mémoire
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		out.RAM = int(m.MemoryLoad)
		out.RAMTotalGB = float64(m.TotalPhys) / (1 << 30)
		out.RAMUsedGB = float64(m.TotalPhys-m.AvailPhys) / (1 << 30)
	}
	// Disque système
	var free, tot, totFree uint64
	root := utf16p(systemDrive())
	if r, _, _ := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&tot)), uintptr(unsafe.Pointer(&totFree))); r != 0 {
		out.DiskFreeGB, out.DiskTotal = float64(free)/(1<<30), float64(tot)/(1<<30)
	}
	// Batterie
	var ps systemPowerStatus
	if r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 && ps.BatteryLifePercent != 255 && ps.BatteryFlag&128 == 0 {
		out.Battery, out.Charging = int(ps.BatteryLifePercent), ps.ACLineStatus == 1
	}
	if up, err := p.SysInfo("uptime"); err == nil {
		out.Uptime = up
	}
	out.GPU = st.gpu()
	return out
}

func systemDrive() string {
	d := syscall.Getenv
	if v, ok := d("SystemDrive"); ok && v != "" {
		return v + `\`
	}
	return `C:\`
}

// gpu : utilisation de la carte graphique (moteurs 3D), par les compteurs de
// performance de Windows (-1 si indisponible).
func (st *perfSampler) gpu() int {
	if !st.gpuTried {
		st.gpuTried = true
		if pPdhOpenQueryW.Find() != nil {
			return -1
		}
		var q, c uintptr
		if r, _, _ := syscall.SyscallN(pPdhOpenQueryW.Addr(), 0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
			return -1
		}
		path := utf16p(`\GPU Engine(*)\Utilization Percentage`)
		r, _, _ := syscall.SyscallN(pPdhAddEnglishCounterW.Addr(), q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c)))
		if r != 0 {
			return -1
		}
		st.gpuQuery, st.gpuCounter = q, c
		pPdhCollectQueryData.Call(q)
		time.Sleep(200 * time.Millisecond) // un compteur de taux a besoin de deux mesures
	}
	if st.gpuCounter == 0 {
		return -1
	}
	pPdhCollectQueryData.Call(st.gpuQuery)
	vals, ok := pdhArray(st.gpuCounter)
	if !ok {
		return -1
	}
	// Comme le Gestionnaire des tâches : chaque moteur (3D, vidéo, calcul…)
	// additionne ses processus ; la carte affiche son moteur le plus occupé.
	engines := map[string]float64{}
	for name, v := range vals {
		engines[gpuEngineKey(name)] += v
	}
	best := 0.0
	for _, v := range engines {
		if v > best {
			best = v
		}
	}
	if best > 100 {
		best = 100
	}
	return int(best + 0.5)
}

// gpuEngineKey : « pid_123_luid_0x0_0x1_phys_0_eng_3_engtype_3D » → le moteur
// (« luid_0x0_0x1_phys_0_eng_3 »), sans le processus.
func gpuEngineKey(name string) string {
	if i := strings.Index(name, "luid_"); i >= 0 {
		name = name[i:]
	}
	if i := strings.Index(name, "_engtype_"); i >= 0 {
		name = name[:i]
	}
	return name
}

// pdhArray : les valeurs d'un compteur à instances (« Network Interface(*) »),
// par nom d'instance.
func pdhArray(counter uintptr) (map[string]float64, bool) {
	var size, count uint32
	r, _, _ := syscall.SyscallN(pPdhGetFormattedCounterArray.Addr(), counter, 0x200 /* PDH_FMT_DOUBLE */, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(r) != 0x800007D2 /* PDH_MORE_DATA */ || size == 0 || size > 4<<20 {
		return nil, false
	}
	buf := make([]byte, size)
	r, _, _ = syscall.SyscallN(pPdhGetFormattedCounterArray.Addr(), counter, 0x200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return nil, false
	}
	const itemSize = 24 // nom (pointeur), état, valeur
	base := uintptr(unsafe.Pointer(&buf[0]))
	out := map[string]float64{}
	for i := 0; i < int(count) && (i+1)*itemSize <= len(buf); i++ {
		status := *(*uint32)(unsafe.Pointer(&buf[i*itemSize+8]))
		if status != 0 && status != 0x00000001 /* PDH_CSTATUS_NEW_DATA */ {
			continue
		}
		v := *(*float64)(unsafe.Pointer(&buf[i*itemSize+16]))
		name := ""
		if np := *(*uintptr)(unsafe.Pointer(&buf[i*itemSize])); np >= base && np < base+uintptr(len(buf)) {
			off := int(np - base)
			var u []uint16
			for k := off; k+1 < len(buf) && len(u) < 256; k += 2 {
				c := uint16(buf[k]) | uint16(buf[k+1])<<8
				if c == 0 {
					break
				}
				u = append(u, c)
			}
			name = syscall.UTF16ToString(u)
		}
		out[name] += v
	}
	return out, true
}

// Réseau : débit reçu et envoyé, toutes cartes confondues.
var netState struct {
	sync.Mutex
	tried         bool
	query, rx, tx uintptr
}

func (p *winPlatform) NetRates() NetInfo {
	st := &netState
	st.Lock()
	defer st.Unlock()
	if !st.tried {
		st.tried = true
		if pPdhOpenQueryW.Find() != nil {
			return NetInfo{Down: -1, Up: -1}
		}
		var q uintptr
		if r, _, _ := syscall.SyscallN(pPdhOpenQueryW.Addr(), 0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
			return NetInfo{Down: -1, Up: -1}
		}
		syscall.SyscallN(pPdhAddEnglishCounterW.Addr(), q, uintptr(unsafe.Pointer(utf16p(`\Network Interface(*)\Bytes Received/sec`))), 0, uintptr(unsafe.Pointer(&st.rx)))
		syscall.SyscallN(pPdhAddEnglishCounterW.Addr(), q, uintptr(unsafe.Pointer(utf16p(`\Network Interface(*)\Bytes Sent/sec`))), 0, uintptr(unsafe.Pointer(&st.tx)))
		st.query = q
		pPdhCollectQueryData.Call(q)
		time.Sleep(250 * time.Millisecond)
	}
	if st.query == 0 || st.rx == 0 {
		return NetInfo{Down: -1, Up: -1}
	}
	pPdhCollectQueryData.Call(st.query)
	sum := func(c uintptr) float64 {
		vals, ok := pdhArray(c)
		if !ok {
			return -1
		}
		t := 0.0
		for name, v := range vals {
			low := strings.ToLower(name)
			if strings.Contains(low, "loopback") || strings.Contains(low, "isatap") || strings.Contains(low, "teredo") {
				continue
			}
			t += v
		}
		return t
	}
	return NetInfo{Down: sum(st.rx), Up: sum(st.tx)}
}
