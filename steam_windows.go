//go:build windows

package main

import (
	"path/filepath"
	"strconv"

	"golang.org/x/sys/windows/registry"
)

func steamRoot() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	p, _, err := k.GetStringValue("SteamPath")
	if err != nil {
		return ""
	}
	return filepath.Clean(p)
}

// steamRunningApp : le numéro du jeu qui tourne (« 0 » ou vide sinon).
func steamRunningApp() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("RunningAppID")
	if err != nil {
		return ""
	}
	return strconv.FormatUint(v, 10)
}
