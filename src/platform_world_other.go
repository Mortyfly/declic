//go:build !windows

package main

func (p *otherPlatform) Notifications() ([]ToastInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]ToastInfo{}, p.Toasts...), nil
}

func (p *otherPlatform) PadButtons() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Pad
}

func (p *otherPlatform) MouseCorner() string { return "" }
