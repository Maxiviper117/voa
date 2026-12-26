//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image"
	"runtime"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// fixtureCPUSurface is a synchronous, headless pixel target for the real
// native host contract. It is not an OS drawable and cannot prove desktop
// window-system behavior.
type fixtureCPUSurface struct {
	host    *nativeWindowHost
	frame   *ownraster.Surface
	blocked bool
}

func (p *fixtureCPUSurface) name() string { return "native-fixture-memory" }
func (p *fixtureCPUSurface) size() (int, int, bool) {
	if p.host == nil {
		return 0, 0, false
	}
	m, ok := p.host.metrics()
	return m.PixelWidth, m.PixelHeight, ok
}
func (p *fixtureCPUSurface) submit(s *ownraster.Surface, dirty []image.Rectangle) error {
	w, h, ok := p.size()
	if !ok || s.W != w || s.H != h {
		return fmt.Errorf("fixture surface stale or closed")
	}
	if p.blocked {
		return errCPUDeferred
	}
	if p.frame == nil || p.frame.W != w || p.frame.H != h {
		p.frame = ownraster.New(w, h)
	}
	for _, r := range dirty {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			lo, hi := y*w+r.Min.X, y*w+r.Max.X
			copy(p.frame.Pixels[lo:hi], s.Pixels[lo:hi])
		}
	}
	return nil
}
func (p *fixtureCPUSurface) read(s *ownraster.Surface) error {
	if p.frame == nil || s.W != p.frame.W || s.H != p.frame.H {
		return fmt.Errorf("fixture readback unavailable or stale")
	}
	copy(s.Pixels, p.frame.Pixels)
	return nil
}
func (p *fixtureCPUSurface) close() { p.host = nil; p.frame = nil }

// OpenCPUFixture pairs the native C host fixture with the production CPU
// rasterizer and a memory-backed presentation target. It is deliberately
// explicit: production OpenRenderer never falls back to a fixture.
func OpenCPUFixture(width, height int) (*Window, *AtlasRenderer, error) {
	if width < 1 || height < 1 || width > 16384 || height > 16384 || int64(width)*int64(height) > 32<<20 {
		return nil, nil, fmt.Errorf("invalid CPU fixture size")
	}
	runtime.LockOSThread()
	h := newNativeHostFixture(width, height)
	if h == nil {
		runtime.UnlockOSThread()
		return nil, nil, fmt.Errorf("native host fixture unavailable")
	}
	return pairNativeHost(h, &fixtureCPUSurface{host: h}, CPU)
}

// SetCPUFixtureBlocked controls backpressure only on an explicitly constructed
// memory fixture, never on a real window. Use on the owner thread.
func SetCPUFixtureBlocked(w *Window, blocked bool) bool {
	if w == nil || w.cpuPresent == nil {
		return false
	}
	p, ok := w.cpuPresent.target.(*fixtureCPUSurface)
	if !ok {
		return false
	}
	p.blocked = blocked
	return true
}
