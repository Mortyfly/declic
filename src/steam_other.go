//go:build !windows

package main

import (
	"os"
	"path/filepath"
)

var steamTestRoot, steamTestRunning string

func steamRoot() string {
	if steamTestRoot != "" {
		return steamTestRoot
	}
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, ".steam", "steam")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func steamRunningApp() string { return steamTestRunning }
