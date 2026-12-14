package main

import (
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// Le processus enfant (ce test relancé) s'arrête quand son « parent » finit.
func TestChildExitsWithParent(t *testing.T) {
	if os.Getenv("DECLIC_CHILD_TEST") == "1" {
		exitWithParent()
		time.Sleep(20 * time.Second)
		os.Exit(3) // pas arrêté à temps
	}
	parent := exec.Command("ping", "-n", "2", "127.0.0.1") // vit environ 1 s
	if err := parent.Start(); err != nil {
		t.Skip("ping indisponible :", err)
	}
	child := exec.Command(os.Args[0], "-test.run=TestChildExitsWithParent")
	child.Env = append(os.Environ(), "DECLIC_CHILD_TEST=1", parentEnv+"="+strconv.Itoa(parent.Process.Pid))
	start := time.Now()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	_ = parent.Wait()
	err := child.Wait()
	if err != nil {
		t.Fatalf("l'enfant ne s'est pas arrêté proprement : %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("arrêt trop tardif : %s", d)
	}
}
