//go:build !windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"
)

// Écran simulé pour les tests hors Windows.

func (p *otherPlatform) OCRWords(path string) ([]OCRWord, error) {
	p.event("ocr %s", path)
	return p.Words, nil
}

func (p *otherPlatform) ClickNamed(process, name string) (string, error) {
	p.mu.Lock()
	buttons := p.Buttons
	p.mu.Unlock()
	for _, b := range buttons {
		if strings.EqualFold(b, name) {
			p.event("clic sur %q (%s)", b, process)
			return b, nil
		}
	}
	return "", fmt.Errorf(T("aucun bouton « %s » dans cette fenêtre"), name)
}

func (p *otherPlatform) LockThread() func() { return func() {} }

type fakeGrabber struct{ n, w, h int }

func (g *fakeGrabber) Size() (int, int) { return g.w, g.h }
func (g *fakeGrabber) Close()           {}
func (g *fakeGrabber) Grab() ([]byte, error) { // un carré qui avance
	b := bytes.Repeat([]byte{255}, g.w*g.h*4)
	for y := 4; y < 12; y++ {
		for x := 0; x < 8; x++ {
			i := (y*g.w + (x+g.n)%g.w) * 4
			b[i], b[i+1], b[i+2] = 200, 40, 20
		}
	}
	g.n++
	return b, nil
}

func (p *otherPlatform) ScreenGrabber(x, y, w, h int) (ScreenGrabber, error) {
	if w == 0 {
		w, h = 200, 100
	}
	return &fakeGrabber{w: w &^ 1, h: h &^ 1}, nil
}

type fakeVideo struct{ f *os.File }

func (v fakeVideo) Frame(b []byte, at time.Duration) error {
	_, err := fmt.Fprintf(v.f, "%d %d\n", at.Milliseconds(), len(b))
	return err
}
func (v fakeVideo) Close() error { return v.f.Close() }

func (p *otherPlatform) VideoWriter(path string, w, h, fps int) (VideoWriter, error) {
	f, err := os.Create(path)
	return fakeVideo{f}, err
}
