package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// Chemins écrits durablement dans Windows (raccourcis .lnk, menu clic droit,
// fichiers .declic, démarrage). Version Store : l'exe vit dans un dossier
// protégé qui change à chaque mise à jour ; on passe par l'alias que le
// paquet installe (%LOCALAPPDATA%\Microsoft\WindowsApps\Declic.exe), et
// l'icône est une copie dans le dossier des données.

//go:embed assets/app.ico
var appIconData []byte

// launchExe : le chemin à mettre dans ce que Windows relancera plus tard.
func launchExe() string {
	exe, _ := os.Executable()
	if storeBuild {
		alias := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "Declic.exe")
		if _, err := os.Lstat(alias); err == nil {
			return alias
		}
	}
	return exe
}

// appIconFile : fichier contenant l'icône de Déclic (index 0).
func appIconFile() string {
	exe, _ := os.Executable()
	if !storeBuild {
		return exe
	}
	ico := filepath.Join(dataDir(), "declic.ico")
	if st, err := os.Stat(ico); err != nil || st.Size() != int64(len(appIconData)) {
		_ = os.MkdirAll(filepath.Dir(ico), 0o755)
		if err := os.WriteFile(ico, appIconData, 0o644); err != nil {
			return exe
		}
	}
	return ico
}

// startedWithWindows : version Store, lancée sans argument juste après
// l'ouverture de session (tâche de démarrage du paquet) : on reste discret.
func startedWithWindows() bool {
	if !storeBuild {
		return false
	}
	ms, _, _ := pGetTickCount64.Call()
	return ms < 4*60*1000
}

var pGetCurrentPackageFamilyName = kernel32.NewProc("GetCurrentPackageFamilyName")

// packageFamilyName : nom de famille du paquet (version Store), "" sinon.
func packageFamilyName() string {
	if pGetCurrentPackageFamilyName.Find() != nil {
		return ""
	}
	n := uint32(256)
	buf := make([]uint16, n)
	if r, _, _ := pGetCurrentPackageFamilyName.Call(uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// physicalPath : version Store, un fichier écrit dans AppData est rangé par
// Windows dans le dossier privé du paquet ; l'Explorateur (icônes de
// raccourcis) a besoin de ce chemin réel.
func physicalPath(p string) string {
	if !storeBuild {
		return p
	}
	pfn := packageFamilyName()
	local := os.Getenv("LOCALAPPDATA")
	if pfn == "" || local == "" {
		return p
	}
	cache := filepath.Join(local, "Packages", pfn, "LocalCache")
	for _, m := range []struct{ base, sub string }{{os.Getenv("APPDATA"), "Roaming"}, {local, "Local"}} {
		if m.base == "" || len(p) <= len(m.base) || !strings.EqualFold(p[:len(m.base)], m.base) || p[len(m.base)] != '\\' {
			continue
		}
		if real := filepath.Join(cache, m.sub, p[len(m.base)+1:]); fileExists(real) {
			return real
		}
		return p
	}
	return p
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// otherAutostart : version Store, valeur « Declic » de la clé Run laissée par
// la version téléchargée ("" si absente).
func otherAutostart() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Declic")
	if err != nil || strings.Contains(strings.ToLower(v), `\windowsapps\`) {
		return ""
	}
	return v
}
