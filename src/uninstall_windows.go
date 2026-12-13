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

// RemoveAppShortcut retire l'entrée « Declic » du menu Démarrer (et son
// dossier s'il est vide).
func (p *winPlatform) RemoveAppShortcut() {
	if storeBuild {
		return
	}
	progs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return
	}
	dir := filepath.Join(progs, "Declic")
	_ = os.Remove(filepath.Join(dir, "Declic.lnk"))
	_ = os.Remove(dir)                    // seulement s'il est vide
	old := filepath.Join(progs, oldBrand) // nom d'avant 0.33
	_ = os.Remove(filepath.Join(old, oldBrand+".lnk"))
	_ = os.Remove(old)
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
