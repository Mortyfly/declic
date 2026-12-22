package main

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Passer de la version téléchargée (GitHub) à la version Microsoft Store, et
// inversement, sans rien perdre. La version Store range ses données dans un
// dossier privé du paquet (Windows l'impose) ; la version téléchargée sait
// le lire et l'écrire, donc c'est elle qui fait les échanges, toujours avec
// une sauvegarde préalable dans Documents › Declic - sauvegardes.

const storePackagePrefix = "MortyFly.Dclic_"

// Fichiers et dossiers de données échangés (ni secret local, ni journaux, ni
// caches de fenêtres).
var dataFiles = []string{"config.json", "shortcuts.json", "clipboard.json", "rangement.json", "connexions.json", "corbeille.json", "applis-recentes.json", "automatisations.json", "onboarded.ok"}
var dataDirs = []string{"themes", "plugins", "icons"}

// storePackageDir : dossier du paquet Store installé ("" si absent).
func storePackageDir() string {
	if storeBuild {
		return ""
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	m, _ := filepath.Glob(filepath.Join(local, "Packages", storePackagePrefix+"*"))
	for _, d := range m {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return ""
}

// storeDataDir : données de la version Store, telles que Windows les range.
func storeDataDir() string {
	if p := storePackageDir(); p != "" {
		return filepath.Join(p, "LocalCache", "Roaming", "Declic")
	}
	return ""
}

// dataTime : dernière modification des raccourcis ou des réglages.
func dataTime(dir string) time.Time {
	var t time.Time
	for _, n := range []string{"shortcuts.json", "config.json"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.ModTime().After(t) {
			t = st.ModTime()
		}
	}
	return t
}

// backupDir zippe les données d'un dossier dans Documents › Declic - sauvegardes.
func backupDir(dir, label string) (string, error) {
	var files []string
	for _, n := range dataFiles {
		p := filepath.Join(dir, n)
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	if len(files) == 0 {
		return "", nil
	}
	dest := brandDir(plat.KnownFolder("documents"), "Declic - sauvegardes")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	return zipPaths(files, filepath.Join(dest, label+" "+time.Now().Format("2006-01-02 15-04-05")+".zip"))
}

// copyData recopie les données d'un dossier à l'autre (fichier par fichier).
func copyData(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, n := range dataFiles {
		if err := replaceFile(filepath.Join(src, n), filepath.Join(dst, n)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, d := range dataDirs {
		root := filepath.Join(src, d)
		_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(src, p)
			return replaceFile(p, filepath.Join(dst, rel))
		})
	}
	return nil
}

// replaceFile remplace dst par une copie de src (écriture puis renommage).
func replaceFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".copie"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

const takeBackMarker = "reprendre-store.todo"

// applyPendingTakeBack : au démarrage (avant de lire les réglages), reprend
// les données de la version Store si cela a été demandé.
func applyPendingTakeBack(dir string) string {
	marker := filepath.Join(dir, takeBackMarker)
	if _, err := os.Stat(marker); err != nil || storeBuild {
		return ""
	}
	_ = os.Remove(marker)
	src := storeDataDir()
	if src == "" || dataTime(src).IsZero() {
		return T("Données de la version Microsoft Store introuvables : rien n'a changé.")
	}
	backup, err := backupDir(dir, "Avant reprise de la version Store")
	if err != nil {
		return T("Sauvegarde impossible, rien n'a été repris : ") + err.Error()
	}
	if err := copyData(src, dir); err != nil {
		return T("Reprise incomplète : ") + err.Error() + " (" + backup + ")"
	}
	logf("données de la version Store reprises depuis %s (sauvegarde : %s)", src, backup)
	return T("Raccourcis et réglages de la version Microsoft Store repris. Sauvegarde de l'état précédent : ") + backup
}

// storeSwitchWarning : au démarrage de la version téléchargée, prévient si
// la version Store a des raccourcis plus récents.
func storeSwitchWarning(dir string) string {
	src := storeDataDir()
	if src == "" {
		return ""
	}
	if st := dataTime(src); !st.IsZero() && st.After(dataTime(dir).Add(time.Minute)) {
		return T("La version Microsoft Store de Declic a des raccourcis plus récents que celle-ci. Pour les reprendre : Réglages › Sauvegarde et partage › « Reprendre les données de la version Store ».")
	}
	return ""
}

func (a *App) storeSyncRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/store-sync", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"installed": storePackageDir() != ""}
		if src := storeDataDir(); src != "" {
			if t := dataTime(src); !t.IsZero() {
				out["storeTime"] = t.UnixMilli()
			}
		}
		if t := dataTime(a.store.dir); !t.IsZero() {
			out["ownTime"] = t.UnixMilli()
		}
		writeJSON(w, 200, out)
	})
	// Version Store → celle-ci : reprise au redémarrage, avant toute lecture.
	api.HandleFunc("POST /api/store-sync/take", func(w http.ResponseWriter, r *http.Request) {
		if storeBuild || storeDataDir() == "" || dataTime(storeDataDir()).IsZero() {
			writeErr(w, 400, T("aucune donnée de la version Microsoft Store sur ce PC"))
			return
		}
		if err := os.WriteFile(filepath.Join(a.store.dir, takeBackMarker), []byte("1"), 0o600); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		cmd := exec.Command(a.exePath, "--restart")
		if err := cmd.Start(); err != nil {
			_ = os.Remove(filepath.Join(a.store.dir, takeBackMarker))
			writeErr(w, 500, err.Error())
			return
		}
		_ = cmd.Process.Release()
		writeJSON(w, 200, map[string]bool{"restarting": true})
	})
	// Celle-ci → version Store (avec sauvegarde de ce que la version Store avait).
	api.HandleFunc("POST /api/store-sync/give", func(w http.ResponseWriter, r *http.Request) {
		dst := storeDataDir()
		if storeBuild || dst == "" {
			writeErr(w, 400, T("la version Microsoft Store n'est pas installée sur ce PC"))
			return
		}
		backup, err := backupDir(dst, "Version Store avant copie")
		if err != nil {
			writeErr(w, 500, T("sauvegarde impossible, rien n'a été copié : ")+err.Error())
			return
		}
		if err := copyData(a.store.dir, dst); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		logf("données copiées vers la version Store (%s), sauvegarde : %s", dst, backup)
		writeJSON(w, 200, map[string]string{"backup": backup})
	})
}

// repointDesktopIcons : version Store, les icônes du Bureau créées par la
// version téléchargée sont refaites pour lancer la version Store.
func (a *App) repointDesktopIcons() {
	if !storeBuild {
		return
	}
	target := launchExe()
	if !strings.Contains(strings.ToLower(target), `\windowsapps\`) {
		return // alias du paquet introuvable : on ne touche à rien
	}
	n := 0
	for _, sc := range a.store.List() {
		var desk, other []string
		for _, f := range sc.Installed {
			if strings.EqualFold(filepath.Ext(f), ".lnk") && !strings.Contains(strings.ToLower(f), `\start menu\`) {
				desk = append(desk, f)
			} else {
				other = append(other, f)
			}
		}
		stale := false
		for _, d := range desk {
			if t := lnkTarget(d); t != "" && !strings.EqualFold(t, target) {
				stale = true
			}
		}
		if !stale {
			continue
		}
		files, err := plat.InstallIcon(sc, true, false)
		if err != nil {
			logf("icône du Bureau de %q : %v", sc.Name, err)
			continue
		}
		_ = a.store.SetInstalled(sc.ID, append(other, files...))
		n++
	}
	if n > 0 {
		logf("version Store : %d icône(s) du Bureau refaite(s) pour lancer cette version", n)
	}
}
