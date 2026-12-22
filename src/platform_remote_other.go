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

func (p *otherPlatform) PenInject(in PenInput) error {
	p.event("stylet %d,%d pression %d près %t posé %t", in.X, in.Y, in.Pressure, in.Near, in.Touch)
	return nil
}
func (p *otherPlatform) PenClose() {}
func (p *otherPlatform) PenTarget(window bool) (PenArea, error) {
	if window {
		return PenArea{100, 100, 801, 601, "Sans titre - Paint"}, nil
	}
	return PenArea{W: 1920, H: 1080}, nil
}
