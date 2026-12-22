//go:build windows

package main

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pingCount(t *testing.T, mark string) int {
	t.Helper()
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", "@(Get-CimInstance Win32_Process -Filter \"Name='PING.EXE'\" | Where-Object CommandLine -like '*"+mark+"*').Count").Output()
	if err != nil {
		t.Skip("liste des programmes indisponible :", err)
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

// Arrêter une commande arrête aussi ce qu'elle a lancé, tout de suite.
func TestCancelStopsChildren(t *testing.T) {
	p := newPlatform()
	for _, shell := range []string{"cmd", "powershell"} {
		mark := map[string]string{"cmd": "127.0.0.71", "powershell": "127.0.0.72"}[shell]
		ctx, cancel := context.WithCancel(context.Background())
		cmd := p.Command(ctx, shell, "ping -n 40 "+mark, false)
		var out strings.Builder
		cmd.Stdout = &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 20 && pingCount(t, mark) == 0; i++ {
			time.Sleep(200 * time.Millisecond)
		}
		if pingCount(t, mark) == 0 {
			t.Fatalf("%s : la commande n'a pas démarré", shell)
		}
		start := time.Now()
		cancel()
		_ = cmd.Wait()
		if d := time.Since(start); d > 4*time.Second {
			t.Fatalf("%s : arrêt en %v", shell, d)
		}
		if pingCount(t, mark) != 0 {
			t.Fatalf("%s : le programme lancé par la commande tourne encore", shell)
		}
	}
}
