package main

import (
	"os"
	"os/exec"
	"strconv"

	"golang.org/x/sys/windows"
)

// Fenêtres de Declic dans leur propre processus (mini-lanceur, fenêtre
// principale, petites fenêtres) : elles s'arrêtent avec le Declic qui les a
// lancées. Sinon, après « Quitter » ou une mise à jour, l'ancien mini-lanceur
// caché restait en mémoire et revenait au raccourci clavier.

const parentEnv = "DECLIC_PARENT_PID"

// childCommand : la commande d'un processus enfant, qui connaît son parent.
func childCommand(exe string, args ...string) *exec.Cmd {
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), parentEnv+"="+strconv.Itoa(os.Getpid()))
	return cmd
}

// exitWithParent : appelé au démarrage d'un processus enfant ; il s'arrête
// dès que son parent n'est plus là (quitté, mis à jour ou planté).
func exitWithParent() {
	pid, err := strconv.Atoi(os.Getenv(parentEnv))
	os.Unsetenv(parentEnv) // pas transmis aux programmes que cette fenêtre lancerait
	if err != nil || pid <= 0 {
		return // lancé à la main : rien à surveiller
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		os.Exit(0) // parent déjà parti
	}
	go func() {
		windows.WaitForSingleObject(h, windows.INFINITE)
		os.Exit(0)
	}()
}
