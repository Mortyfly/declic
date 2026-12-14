//go:build !windows

package main

// exitWithParent : seulement sous Windows (voir child_windows.go).
func exitWithParent() {}
