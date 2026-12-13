package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// refreshShellIcon : Windows garde l'icône d'un fichier en cache, par chemin.
// Après un changement d'icône (mise à jour en un clic au même endroit),
// l'Explorateur, le Gestionnaire des tâches et l'en-tête des notifications
// montraient encore l'ancienne. Au premier lancement avec une icône
// différente, on demande au Bureau de relire celle de l'exe et de vider son
// cache. Rien n'est supprimé ; la version Store a les icônes de son paquet.
func refreshShellIcon() {
	if storeBuild {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	sum := sha256.Sum256(appIconData)
	stamp := hex.EncodeToString(sum[:8]) + "|" + exe
	file := filepath.Join(dataDir(), "icon.stamp")
	if b, err := os.ReadFile(file); err == nil && string(b) == stamp {
		return
	}
	if p, err := syscall.UTF16PtrFromString(exe); err == nil {
		pSHChangeNotify.Call(0x00002000, 0x0005, uintptr(unsafe.Pointer(p)), 0) // SHCNE_UPDATEITEM, SHCNF_PATHW
	}
	pSHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED : cache d'icônes relu
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, []byte(stamp), 0o644)
}
