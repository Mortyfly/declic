//go:build windows

package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

// Volume général et mélangeur par appli (Core Audio).

var (
	iidIAudioSessionManager2 = parseGUID("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	iidIAudioSessionControl2 = parseGUID("{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}")
	iidISimpleAudioVolume    = parseGUID("{87CE5498-68D6-44E5-9215-6DA47EF883D8}")
)

func floatArg(f float32) uintptr { return uintptr(math.Float32bits(f)) }

// MasterVolume : le volume de la sortie par défaut (0 à 100) et s'il est coupé.
func (p *winPlatform) MasterVolume() (int, bool, error) {
	var lvl float32
	var m int32
	err := withEndpointVolume(false, func(vol uintptr) error {
		if hr, _, _ := syscall.SyscallN(vtbl(vol, 9), vol, uintptr(unsafe.Pointer(&lvl))); hr != 0 { // GetMasterVolumeLevelScalar
			return fmt.Errorf("GetMasterVolumeLevelScalar 0x%X", uint32(hr))
		}
		syscall.SyscallN(vtbl(vol, 15), vol, uintptr(unsafe.Pointer(&m))) // GetMute
		return nil
	})
	return int(lvl*100 + 0.5), m != 0, err
}

// SetMasterVolume règle le volume général (0 à 100), sans passer par PowerShell.
func (p *winPlatform) SetMasterVolume(level int) error {
	level = max(0, min(100, level))
	return withEndpointVolume(false, func(vol uintptr) error {
		if hr, _, _ := syscall.SyscallN(vtbl(vol, 7), vol, floatArg(float32(level)/100), 0); hr != 0 { // SetMasterVolumeLevelScalar
			return fmt.Errorf(T("Windows refuse de changer le volume (0x%X)"), uint32(hr))
		}
		return nil
	})
}

// withSessions parcourt les sessions audio de toutes les sorties : avec un
// mélangeur (Sonar, Voicemeeter), chaque appli peut jouer ailleurs que dans la
// sortie par défaut.
func withSessions(f func(pid uint32, sav uintptr) error) error {
	return withSessionStates(func(pid uint32, _ int32, sav uintptr) error { return f(pid, sav) })
}

// withSessionStates : pareil, avec l'état de la session (1 = du son sort en ce moment).
func withSessionStates(f func(pid uint32, state int32, sav uintptr) error) error {
	return onCOMThread(func() error {
		var en uintptr
		hr, _, _ := syscall.SyscallN(pCoCreateInstance.Addr(), uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, 23,
			uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&en)))
		if hr != 0 || en == 0 {
			return fmt.Errorf(T("audio de Windows indisponible (0x%X)"), uint32(hr))
		}
		defer comRelease(en)
		var coll uintptr
		if hr, _, _ = syscall.SyscallN(vtbl(en, 3), en, 0, 1, uintptr(unsafe.Pointer(&coll))); hr != 0 || coll == 0 { // EnumAudioEndpoints (actives)
			return errors.New(T("aucune sortie audio trouvée"))
		}
		defer comRelease(coll)
		var n uint32
		syscall.SyscallN(vtbl(coll, 3), coll, uintptr(unsafe.Pointer(&n)))
		if n == 0 {
			return errors.New(T("aucune sortie audio trouvée"))
		}
		var err error
		done := false
		for i := uint32(0); i < n && i < 32; i++ {
			var dev uintptr
			if hr, _, _ := syscall.SyscallN(vtbl(coll, 4), coll, uintptr(i), uintptr(unsafe.Pointer(&dev))); hr != 0 || dev == 0 {
				continue
			}
			if e := deviceSessions(dev, f); e != nil {
				err = e
			} else {
				done = true
			}
			comRelease(dev)
		}
		if done {
			return nil
		}
		return err
	})
}

func deviceSessions(dev uintptr, f func(pid uint32, state int32, sav uintptr) error) error {
	var mgr uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(dev, 3), dev, uintptr(unsafe.Pointer(&iidIAudioSessionManager2)), 23, 0, uintptr(unsafe.Pointer(&mgr))); hr != 0 || mgr == 0 {
		return fmt.Errorf(T("mélangeur inaccessible (0x%X)"), uint32(hr))
	}
	defer comRelease(mgr)
	var list uintptr
	if hr, _, _ := syscall.SyscallN(vtbl(mgr, 5), mgr, uintptr(unsafe.Pointer(&list))); hr != 0 || list == 0 { // GetSessionEnumerator
		return fmt.Errorf(T("mélangeur inaccessible (0x%X)"), uint32(hr))
	}
	defer comRelease(list)
	var n int32
	syscall.SyscallN(vtbl(list, 3), list, uintptr(unsafe.Pointer(&n))) // GetCount
	for i := int32(0); i < n && i < 128; i++ {
		var ctl uintptr
		if hr, _, _ := syscall.SyscallN(vtbl(list, 4), list, uintptr(i), uintptr(unsafe.Pointer(&ctl))); hr != 0 || ctl == 0 { // GetSession
			continue
		}
		var ctl2, sav uintptr
		syscall.SyscallN(vtbl(ctl, 0), ctl, uintptr(unsafe.Pointer(&iidIAudioSessionControl2)), uintptr(unsafe.Pointer(&ctl2)))
		syscall.SyscallN(vtbl(ctl, 0), ctl, uintptr(unsafe.Pointer(&iidISimpleAudioVolume)), uintptr(unsafe.Pointer(&sav)))
		var state int32
		syscall.SyscallN(vtbl(ctl, 3), ctl, uintptr(unsafe.Pointer(&state))) // GetState : 2 = expirée
		var pid uint32
		if ctl2 != 0 {
			syscall.SyscallN(vtbl(ctl2, 14), ctl2, uintptr(unsafe.Pointer(&pid))) // GetProcessId
			comRelease(ctl2)
		}
		if sav != 0 && state != 2 {
			_ = f(pid, state, sav)
		}
		if sav != 0 {
			comRelease(sav)
		}
		comRelease(ctl)
	}
	return nil
}

func processNamesByPID() map[uint32]string {
	out := map[uint32]string{}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return out
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out[e.ProcessID] = syscall.UTF16ToString(e.ExeFile[:])
	}
	return out
}

func sessionName(pid uint32, names map[uint32]string) string {
	if pid == 0 {
		return T("Sons système")
	}
	n := names[pid]
	if n == "" || strings.EqualFold(n, "audiodg.exe") { // le moteur audio de Windows lui-même
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(n, ".exe"), ".EXE")
}

// AudioSessions : le volume de chaque appli qui joue du son (comme le mélangeur de Windows).
func (p *winPlatform) AudioSessions() ([]AudioSession, error) {
	names := processNamesByPID()
	byName := map[string]*AudioSession{}
	hideSelf, self := live.listening() && !soundsPlaying(), uint32(os.Getpid())
	live := map[string]bool{}
	err := withSessionStates(func(pid uint32, state int32, sav uintptr) error {
		name := sessionName(pid, names)
		// Suivre le son du PC ouvre une ligne muette au nom de Declic : seule sa
		// table de sons a sa place dans le mélangeur.
		if name == "" || hideSelf && pid == self {
			return nil
		}
		var lvl float32
		var m int32
		syscall.SyscallN(vtbl(sav, 4), sav, uintptr(unsafe.Pointer(&lvl))) // GetMasterVolume
		syscall.SyscallN(vtbl(sav, 6), sav, uintptr(unsafe.Pointer(&m)))   // GetMute
		k := strings.ToLower(name)
		if s, ok := byName[k]; ok && (live[k] || state != 1) {
			if live[k] == (state == 1) { // la même appli deux fois : la plus forte
				s.Level, s.Muted = max(s.Level, int(lvl*100+0.5)), s.Muted && m != 0
			}
			return nil
		}
		live[k] = state == 1 // une session qui joue passe avant une session en attente
		byName[k] = &AudioSession{Active: state == 1, Name: name, Level: int(lvl*100 + 0.5), Muted: m != 0}
		return nil
	})
	out := []AudioSession{}
	for _, s := range byName {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, err
}

// SetSessionVolume règle une appli du mélangeur (level < 0 : inchangé ; mute -1 : inchangé).
func (p *winPlatform) SetSessionVolume(name string, level, mute int) error {
	names := processNamesByPID()
	found := false
	err := withSessions(func(pid uint32, sav uintptr) error {
		if !strings.EqualFold(sessionName(pid, names), name) {
			return nil
		}
		found = true
		if level >= 0 {
			syscall.SyscallN(vtbl(sav, 3), sav, floatArg(float32(min(100, level))/100), 0) // SetMasterVolume
		}
		if mute >= 0 {
			syscall.SyscallN(vtbl(sav, 5), sav, uintptr(mute), 0) // SetMute
		}
		return nil
	})
	if err == nil && !found {
		err = fmt.Errorf(T("« %s » ne joue pas de son en ce moment"), name)
	}
	return err
}
