//go:build windows

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

// menuBase : clé « shell » de l'Explorateur pour une cible (extension,
// tous les fichiers, dossiers), dans HKCU : aucun droit administrateur.
func menuBase(target string) string {
	switch target {
	case "*":
		return `Software\Classes\*\shell`
	case "Directory":
		return `Software\Classes\Directory\shell`
	}
	return `Software\Classes\SystemFileAssociations\` + target + `\shell`
}

func deleteTree(root registry.Key, path string) {
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS)
	if err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			deleteTree(root, path+`\`+n)
		}
	}
	_ = registry.DeleteKey(root, path)
}

func setVerb(path, name, icon, command string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	_ = k.SetStringValue("MUIVerb", name)
	_ = k.SetStringValue("Icon", icon)
	k.Close()
	c, _, err := registry.CreateKey(registry.CURRENT_USER, path+`\command`, registry.ALL_ACCESS)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.SetStringValue("", command)
}

func (p *winPlatform) SetFileMenu(entries []MenuEntry) error {
	if storeBuild {
		return nil // version Store : registre isolé par Windows, menus invisibles
	}
	listFile := filepath.Join(dataDir(), "menu-cles.json")
	// 1. On retire tout ce que Déclic avait posé (liste gardée à part).
	var old []string
	if b, err := os.ReadFile(listFile); err == nil {
		_ = json.Unmarshal(b, &old)
	}
	for _, k := range old {
		if strings.Contains(k, `\Declic`) {
			deleteTree(registry.CURRENT_USER, k)
		}
	}
	// 2. On regroupe par cible et on écrit.
	exe := launchExe()
	icon := appIconFile() + ",0"
	byTarget := map[string][]MenuEntry{}
	var order []string
	for _, e := range entries {
		for _, t := range e.Targets {
			if byTarget[t] == nil {
				order = append(order, t)
			}
			byTarget[t] = append(byTarget[t], e)
		}
	}
	var created []string
	var firstErr error
	cmd := func(id string) string { return `"` + exe + `" menu ` + id + ` "%1"` }
	for _, t := range order {
		base := menuBase(t)
		list := byTarget[t]
		if len(list) <= 3 {
			// Peu d'entrées : directement dans le menu, avec l'icône Déclic.
			for _, e := range list {
				path := base + `\Declic.` + e.ID
				if err := setVerb(path, e.Name, icon, cmd(e.ID)); err != nil && firstErr == nil {
					firstErr = err
				}
				created = append(created, path)
			}
			continue
		}
		// Sinon un sous-menu « Déclic ».
		path := base + `\Declic`
		k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		_ = k.SetStringValue("MUIVerb", "Déclic")
		_ = k.SetStringValue("Icon", icon)
		_ = k.SetStringValue("SubCommands", "")
		k.Close()
		created = append(created, path)
		for i, e := range list {
			sub := path + `\shell\` + string(rune('A'+i/26)) + string(rune('A'+i%26)) + "-" + e.ID
			if err := setVerb(sub, e.Name, icon, cmd(e.ID)); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	b, _ := json.Marshal(created)
	_ = os.WriteFile(listFile, b, 0o600)
	pSHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED : l'Explorateur relit les menus
	return firstErr
}

// Menu clic droit « classique » de Windows 11 (celui de Windows 10, qui
// affiche directement les entrées ajoutées par les applis).
const classicMenuKey = `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}`

func (p *winPlatform) ClassicMenu() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, classicMenuKey+`\InprocServer32`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func (p *winPlatform) SetClassicMenu(on bool) error {
	if on {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, classicMenuKey+`\InprocServer32`, registry.ALL_ACCESS)
		if err != nil {
			return err
		}
		err = k.SetStringValue("", "")
		k.Close()
		if err != nil {
			return err
		}
	} else {
		deleteTree(registry.CURRENT_USER, classicMenuKey)
	}
	// Redémarre l'Explorateur pour appliquer (la barre des tâches clignote une seconde).
	kill := exec.Command("taskkill.exe", "/f", "/im", "explorer.exe")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
	time.Sleep(800 * time.Millisecond)
	return exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe")).Start()
}
