package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"syscall"
	"time"
	"unsafe"
)

// Écoute de la sortie audio (WASAPI « loopback ») : ce qui part vers les
// enceintes ou le casque, jamais le micro.

var (
	iidIAudioClient        = parseGUID("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	iidIAudioCaptureClient = parseGUID("{C8ADBD64-E71E-48A0-A4DE-185C395CD317}")
)

type waveFormat struct {
	Tag, Channels     uint16
	Rate, BytesPerSec uint32
	Align, Bits       uint16
	Extra             uint16
}

// captureOutput suit la sortie où le son passe vraiment : sur un PC avec
// plusieurs sorties (SteelSeries Sonar, casque et enceintes), la musique ne va
// pas toujours dans celle par défaut. Au bout de deux secondes de silence, la
// plus forte est reprise.
func captureOutput(wanted func() (bool, time.Duration), sink func(s []float32, rate int, at time.Time)) error {
	return onCOMThread(func() error {
		turn, fails, still := 0, 0, 0
		for on, _ := wanted(); on; on, _ = wanted() {
			heard := false
			dev, err := loudestOutput(turn)
			if err != nil {
				return err
			}
			err = captureDevice(dev, wanted, func(s []float32, rate int, at time.Time) { heard = true; sink(s, rate, at) })
			comRelease(dev)
			turn++
			if err != nil {
				if fails++; fails >= 4 {
					return err
				}
				time.Sleep(300 * time.Millisecond)
			} else {
				fails = 0
			}
			// Son coupé partout : inutile d'essayer les sorties sans relâche.
			if still++; heard {
				still = 0
			}
			for i := 0; still > 6 && i < 20; i++ {
				if on, _ := wanted(); !on {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
		}
		return nil
	})
}

// loudestOutput : la sortie qui fait le plus de bruit ; si aucune ne se laisse
// mesurer, chacune à son tour, en commençant par celle par défaut.
func loudestOutput(turn int) (uintptr, error) {
	var en uintptr
	if hr, _, _ := syscall.SyscallN(pCoCreateInstance.Addr(), uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, 23,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en))); hr != 0 || en == 0 {
		return 0, fmt.Errorf(T("audio de Windows indisponible (0x%X)"), uint32(hr))
	}
	defer comRelease(en)
	type out struct {
		dev  uintptr
		peak float32
	}
	var list []out
	var def uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(en, 4), en, 0, 0, uintptr(unsafe.Pointer(&def))); hr == 0 && def != 0 {
		list = append(list, out{def, devicePeak(def) * 1.05}) // à égalité, celle par défaut
	}
	var coll uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(en, 3), en, 0, 1, uintptr(unsafe.Pointer(&coll))); hr == 0 && coll != 0 { // EnumAudioEndpoints (actives)
		var n uint32
		syscall.SyscallN(vtbl(coll, 3), coll, uintptr(unsafe.Pointer(&n)))
		for i := uint32(0); i < n && i < 24; i++ {
			var d uintptr
			if hr, _, _ := syscall.SyscallN(vtbl(coll, 4), coll, uintptr(i), uintptr(unsafe.Pointer(&d))); hr == 0 && d != 0 {
				list = append(list, out{d, devicePeak(d)})
			}
		}
		comRelease(coll)
	}
	if len(list) == 0 {
		return 0, errors.New(T("aucune sortie audio trouvée"))
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].peak > list[j].peak })
	pick := 0
	if list[0].peak < 0.0005 {
		pick = turn % len(list)
	}
	for i, o := range list {
		if i != pick {
			comRelease(o.dev)
		}
	}
	return list[pick].dev, nil
}

func devicePeak(dev uintptr) float32 {
	var m uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(dev, 3), dev, uintptr(unsafe.Pointer(&iidAudioMeter)), 23, 0, uintptr(unsafe.Pointer(&m))); hr != 0 || m == 0 {
		return 0
	}
	defer comRelease(m)
	top := float32(0)
	for i := 0; i < 3; i++ { // un creux entre deux coups ne trompe pas la mesure
		var v uint32
		syscall.SyscallN(vtbl(m, 3), m, uintptr(unsafe.Pointer(&v)))
		top = max(top, math.Float32frombits(v))
		if i < 2 {
			time.Sleep(12 * time.Millisecond)
		}
	}
	return top
}

func captureDevice(dev uintptr, wanted func() (bool, time.Duration), sink func(s []float32, rate int, at time.Time)) error {
	var cl uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(dev, 3), dev, uintptr(unsafe.Pointer(&iidIAudioClient)), 23, 0, uintptr(unsafe.Pointer(&cl))); hr != 0 || cl == 0 {
		return fmt.Errorf("IAudioClient 0x%X", uint32(hr))
	}
	defer comRelease(cl)
	var wf *waveFormat
	if hr, _, _ := syscall.SyscallN(vtbl(cl, 8), cl, uintptr(unsafe.Pointer(&wf))); hr != 0 || wf == nil { // GetMixFormat
		return fmt.Errorf("GetMixFormat 0x%X", uint32(hr))
	}
	defer pCoTaskMemFree.Call(uintptr(unsafe.Pointer(wf)))
	rate, ch := int(wf.Rate), int(wf.Channels)
	if wf.Bits != 32 || ch < 1 || rate < 8000 || (wf.Tag != 3 && wf.Tag != 0xFFFE) {
		return fmt.Errorf("format %d/%d bits", wf.Tag, wf.Bits)
	}
	const loopback, buffer = 0x00020000, 5000000 // 500 ms, en centaines de ns
	if hr, _, _ := syscall.SyscallN(vtbl(cl, 3), cl, 0, loopback, buffer, 0, uintptr(unsafe.Pointer(wf)), 0); hr != 0 {
		return fmt.Errorf("IAudioClient.Initialize 0x%X", uint32(hr))
	}
	var cap uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(cl, 14), cl, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&cap))); hr != 0 || cap == 0 {
		return fmt.Errorf("IAudioCaptureClient 0x%X", uint32(hr))
	}
	defer comRelease(cap)
	if hr, _, _ := syscall.SyscallN(vtbl(cl, 10), cl); hr != 0 {
		return fmt.Errorf("IAudioClient.Start 0x%X", uint32(hr))
	}
	defer syscall.SyscallN(vtbl(cl, 11), cl)
	loudAt := time.Now()
	mono := make([]float32, 0, 4096)
	for on, pace := wanted(); on; on, pace = wanted() {
		time.Sleep(pace)
		mono = mono[:0]
		for {
			var next uint32
			if hr, _, _ := syscall.SyscallN(vtbl(cap, 5), cap, uintptr(unsafe.Pointer(&next))); hr != 0 { // GetNextPacketSize
				return fmt.Errorf("sortie audio changée (0x%X)", uint32(hr))
			}
			if next == 0 {
				break
			}
			var data unsafe.Pointer
			var frames, flags uint32
			if hr, _, _ := syscall.SyscallN(vtbl(cap, 3), cap, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&flags)), 0, 0); int32(hr) < 0 {
				return fmt.Errorf("GetBuffer 0x%X", uint32(hr))
			}
			if frames > 0 && data != nil {
				if flags&2 != 0 { // AUDCLNT_BUFFERFLAGS_SILENT
					mono = append(mono, make([]float32, frames)...)
				} else {
					for i, s := 0, unsafe.Slice((*float32)(data), int(frames)*ch); i < len(s); i += ch {
						v := s[i]
						if ch > 1 {
							v = (v + s[i+1]) / 2
						}
						if v > 0.0008 || v < -0.0008 {
							loudAt = time.Now()
						}
						mono = append(mono, v)
					}
				}
			}
			syscall.SyscallN(vtbl(cap, 4), cap, uintptr(frames)) // ReleaseBuffer
		}
		if len(mono) > 0 && time.Since(loudAt) < 2*time.Second {
			sink(mono, rate, time.Now())
		}
		if time.Since(loudAt) > 2*time.Second {
			return nil // silence ici : voir si le son passe par une autre sortie
		}
	}
	return nil
}
