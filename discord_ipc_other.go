//go:build !windows

package main

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// Canal local de Discord hors Windows : socket discord-ipc-N.
func dialDiscordIPC() (io.ReadWriteCloser, error) {
	for _, dir := range []string{os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("TMPDIR"), "/tmp"} {
		if dir == "" {
			continue
		}
		for i := 0; i < 10; i++ {
			if c, err := net.Dial("unix", filepath.Join(dir, "discord-ipc-"+strconv.Itoa(i))); err == nil {
				return c, nil
			}
		}
	}
	return nil, errors.New(T("Discord n'est pas ouvert"))
}
