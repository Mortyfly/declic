//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func (p *winPlatform) RevealFile(path string) {
	cmd := exec.Command("explorer.exe", "/select,"+path)
	_ = cmd.Start()
}

// RemoveAppShortcut retire l'entrée « Déclic » du menu Démarrer (et son
// dossier s'il est vide).
func (p *winPlatform) RemoveAppShortcut() {
	if storeBuild {
		return
	}
	progs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return
	}
	dir := filepath.Join(progs, "Déclic")
	_ = os.Remove(filepath.Join(dir, "Déclic.lnk"))
	_ = os.Remove(dir) // seulement s'il est vide
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func processAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

// quitApp : même sortie que « Quitter » dans le menu de l'icône.
func quitApp() {
	removeTrayIcon()
	markStopped(dataDir())
	os.Exit(0)
}
