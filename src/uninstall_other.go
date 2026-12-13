//go:build !windows

package main

import "os/exec"

func hideConsole(cmd *exec.Cmd) {}
func processAlive(pid int) bool { return false }
func quitApp()                  { logf("fermeture demandée (simulation)") }
