//go:build !windows

package main

func (p *otherPlatform) Pointer(ev PointerEvent) error {
	p.event("pavé %d,%d molette %d,%d %s", ev.DX, ev.DY, ev.Wheel, ev.HWheel, ev.Op)
	return nil
}

func (p *otherPlatform) FullscreenApp() FullscreenInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Full
}
