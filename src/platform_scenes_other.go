//go:build !windows

package main

func (p *otherPlatform) WindowStates() []WindowState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]WindowState{}, p.Places...)
}

func (p *otherPlatform) SetWindowState(h uintptr, s WindowState) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.Places {
		if w := &p.Places[i]; w.Handle == h {
			w.X, w.Y, w.W, w.H, w.Show = s.X, s.Y, s.W, s.H, s.Show
		}
	}
	return nil
}

func (p *otherPlatform) Wallpaper() string { return p.Wall }
