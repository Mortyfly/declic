package main

import (
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// ---------------------------------------------------------------------------
// « Retirer Declic de ce PC » : ce que Declic a posé dans Windows est retiré
// (démarrage, Envoyer vers, menus clic droit, icônes, menu Démarrer), une
// sauvegarde est faite, puis Declic se ferme (relancé, il reposerait tout).
// Les données ne partent qu'à la demande, et seulement dans la corbeille.
// Le fichier Declic.exe reste à supprimer à la main : son dossier s'ouvre.

func (a *App) hUninstallPC(w http.ResponseWriter, r *http.Request) {
	if storeBuild {
		writeErr(w, 400, T("La version Microsoft Store se désinstalle depuis Paramètres de Windows › Applications."))
		return
	}
	var body struct{ RemoveData bool }
	_ = readJSON(r, &body)
	backup, err := a.backupData()
	if err != nil && body.RemoveData {
		writeErr(w, 500, T("sauvegarde impossible, rien n'a été retiré : ")+err.Error())
		return
	}
	_ = plat.SetAutostart(false)
	_ = plat.SetSendTo(false)
	_ = plat.SetFileMenu(nil)
	for _, sc := range a.store.List() {
		if len(sc.Installed) > 0 {
			plat.RemoveIcon(sc)
		}
	}
	plat.RemoveAppShortcut()
	logf("retrait de Declic de ce PC (données à la corbeille : %v), sauvegarde : %s", body.RemoveData, backup)
	writeJSON(w, 200, map[string]any{"backup": backup})
	go func() {
		time.Sleep(800 * time.Millisecond) // la réponse part d'abord
		exe, _ := os.Executable()
		plat.RevealFile(exe)
		if body.RemoveData {
			// Le dossier de données est encore utilisé : un petit processus
			// attend la fermeture, puis le met à la corbeille.
			cmd := exec.Command(exe, "--trash-data", strconv.Itoa(os.Getpid()))
			hideConsole(cmd)
			_ = cmd.Start()
		}
		quitApp()
	}()
}

// trashDataLater : « Declic.exe --trash-data <pid> » attend la fin de Declic
// (au plus 30 s), puis met son dossier de données à la corbeille.
func trashDataLater(pid int) int {
	dir := dataDir()
	for i := 0; i < 60 && processAlive(pid); i++ {
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	plat = newPlatform()
	if err := plat.Trash([]string{dir}); err != nil {
		return 1
	}
	return 0
}
