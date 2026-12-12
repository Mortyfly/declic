package main

import (
	"errors"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// Canal local de Discord : \\.\pipe\discord-ipc-0 (à 9). Entrées-sorties
// asynchrones, pour qu'une lecture en attente s'annule à la fermeture.
type discordPipe struct {
	h      windows.Handle
	closed atomic.Bool
	busy   sync.WaitGroup
	once   sync.Once
}

func dialDiscordIPC() (io.ReadWriteCloser, error) {
	for i := 0; i < 10; i++ {
		name, _ := windows.UTF16PtrFromString(`\\.\pipe\discord-ipc-` + strconv.Itoa(i))
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return &discordPipe{h: h}, nil
		}
	}
	return nil, errors.New(T("Discord n'est pas ouvert"))
}

func (p *discordPipe) do(b []byte, write bool) (int, error) {
	if p.closed.Load() {
		return 0, io.EOF
	}
	p.busy.Add(1)
	defer p.busy.Done()
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	ov := &windows.Overlapped{HEvent: ev}
	var n uint32
	if write {
		err = windows.WriteFile(p.h, b, &n, ov)
	} else {
		err = windows.ReadFile(p.h, b, &n, ov)
	}
	if err == windows.ERROR_IO_PENDING {
		err = windows.GetOverlappedResult(p.h, ov, &n, true)
	}
	if err == windows.ERROR_MORE_DATA {
		err = nil // message plus long que le tampon : la suite vient à la lecture suivante
	}
	if err != nil {
		if p.closed.Load() || err == windows.ERROR_BROKEN_PIPE || err == windows.ERROR_PIPE_NOT_CONNECTED {
			return int(n), io.EOF
		}
		return int(n), err
	}
	return int(n), nil
}

func (p *discordPipe) Read(b []byte) (int, error)  { return p.do(b, false) }
func (p *discordPipe) Write(b []byte) (int, error) { return p.do(b, true) }

func (p *discordPipe) Close() error {
	p.once.Do(func() {
		p.closed.Store(true)
		_ = windows.CancelIoEx(p.h, nil)
		done := make(chan struct{})
		go func() { p.busy.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		_ = windows.CloseHandle(p.h)
	})
	return nil
}
