//go:build !windows

package main

func (p *otherPlatform) BasketTab(on bool, look BasketLook, d BasketDrop) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Basket, p.BasketOn = d, on
}

func (p *otherPlatform) BasketCount(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.BasketN = n
}
