package main

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Faux Discord : canal nommé discord-ipc-7 ; échange d'un message, puis une
// lecture en attente doit s'interrompre à la fermeture.
func TestDiscordPipe(t *testing.T) {
	// Un vrai Discord ouvert (discord-ipc-0 à 6) serait trouvé avant le faux.
	// Liste des canaux sans les ouvrir (ouvrir celui de Discord le dérangerait).
	pipes, _ := os.ReadDir(`\\.\pipe\`)
	for _, p := range pipes {
		for i := 0; i < 7; i++ {
			if p.Name() == "discord-ipc-"+strconv.Itoa(i) {
				t.Skip("Discord est ouvert sur ce PC : test du faux canal impossible")
			}
		}
	}
	name, _ := windows.UTF16PtrFromString(`\\.\pipe\discord-ipc-7`)
	srv, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Skip("canal nommé indisponible :", err)
	}
	defer windows.CloseHandle(srv)
	got := make(chan string, 1)
	go func() {
		_ = windows.ConnectNamedPipe(srv, nil)
		_, b, err := rpcRead(readerFunc(func(p []byte) (int, error) {
			var n uint32
			err := windows.ReadFile(srv, p, &n, nil)
			return int(n), err
		}))
		if err != nil {
			got <- "err:" + err.Error()
			return
		}
		got <- string(b)
		hdr, _ := json.Marshal(map[string]string{"cmd": "DISPATCH", "evt": "READY"})
		var w uint32
		frame := append([]byte{1, 0, 0, 0, byte(len(hdr)), 0, 0, 0}, hdr...)
		_ = windows.WriteFile(srv, frame, &w, nil)
	}()
	c, err := dialDiscordIPC()
	if err != nil {
		t.Fatal(err)
	}
	if err := rpcWrite(c, 0, map[string]any{"v": 1, "client_id": "42"}); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-got:
		if s != `{"client_id":"42","v":1}` {
			t.Fatalf("reçu : %s", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("le faux Discord n'a rien reçu")
	}
	op, b, err := rpcRead(c)
	if err != nil || op != 1 || len(b) == 0 {
		t.Fatalf("réponse : %d %s %v", op, b, err)
	}
	// Lecture en attente (le serveur ne dit plus rien) : Close l'interrompt.
	done := make(chan error, 1)
	go func() { _, _, err := rpcRead(c); done <- err }()
	time.Sleep(200 * time.Millisecond)
	_ = c.Close()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("lecture non interrompue par Close")
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }
