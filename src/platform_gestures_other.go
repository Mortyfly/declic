//go:build !windows

package main

func (p *otherPlatform) WatchGestures(emit func(Gesture), finish func()) (func(), error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Gestures = emit
	return func() { p.mu.Lock(); p.Gestures = nil; p.mu.Unlock() }, nil
}
