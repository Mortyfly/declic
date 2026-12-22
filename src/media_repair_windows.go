package main

import (
	"errors"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Le service « Lecture en cours » de Windows (NPSMSvc) se bloque parfois : plus
// aucune appli ne sait alors ce qui joue. Il tourne au nom de l'utilisateur :
// l'arrêter suffit, Windows le relance tout seul en trois secondes. Seulement
// à la demande (bouton du widget Média).

const mediaService = "NPSMSvc_"

// mediaServicePID : le processus du service, et combien de services il porte.
func mediaServicePID() (pid uint32, shared int, err error) {
	mgr, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return 0, 0, err
	}
	defer windows.CloseServiceHandle(mgr)
	buf := make([]byte, 256<<10) // le plus que Windows accepte en un appel
	var need, n, resume uint32
	per := map[uint32]int{}
	for {
		err = windows.EnumServicesStatusEx(mgr, 0, windows.SERVICE_WIN32, windows.SERVICE_ACTIVE, &buf[0], uint32(len(buf)), &need, &n, &resume, nil)
		if err != nil && err != windows.ERROR_MORE_DATA {
			return 0, 0, err
		}
		if n > 0 {
			for _, s := range unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), n) {
				id := s.ServiceStatusProcess.ProcessId
				per[id]++
				if strings.HasPrefix(windows.UTF16PtrToString(s.ServiceName), mediaService) {
					pid = id
				}
			}
		}
		if err == nil || n == 0 {
			break
		}
	}
	return pid, per[pid], nil
}

// MediaRepair relance le service de lecture de Windows.
func (p *winPlatform) MediaRepair() error {
	pid, shared, err := mediaServicePID()
	if err != nil {
		return err
	}
	if pid != 0 {
		// Le même processus porte d'autres services (PC avec peu de mémoire) :
		// ne pas les arrêter avec lui.
		if shared != 1 {
			return errors.New(T("ce service de Windows est partagé avec d'autres : rouvrir la session pour le relancer"))
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			return errors.New(T("Windows refuse de relancer son service de lecture : rouvrir la session"))
		}
		err = windows.TerminateProcess(h, 1)
		_ = windows.CloseHandle(h)
		if err != nil {
			return errors.New(T("Windows refuse de relancer son service de lecture : rouvrir la session"))
		}
		logf("lecture en cours : service de Windows relancé à la demande (processus %d)", pid)
		for end := time.Now().Add(9 * time.Second); ; time.Sleep(250 * time.Millisecond) {
			if n, _, err := mediaServicePID(); err == nil && n != 0 && n != pid {
				break
			}
			if time.Now().After(end) {
				return errors.New(T("le service de lecture de Windows n'est pas revenu : rouvrir la session"))
			}
		}
	}
	w := &mediaW
	w.mu.Lock()
	w.failures, w.lastErr, w.info, w.at = 0, "", MediaInfo{}, time.Time{}
	if w.cmd != nil && w.cmd.Process != nil {
		w.restart = true
		_ = w.cmd.Process.Kill() // relancé à neuf au prochain relevé
	}
	w.mu.Unlock()
	return nil
}
