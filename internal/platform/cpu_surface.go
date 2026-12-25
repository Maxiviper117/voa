//go:build linux || (windows && amd64)

package platform

/*
#cgo linux LDFLAGS: -lX11 -lxcb -lxcb-shm
#cgo windows LDFLAGS: -lgdi32 -luser32
#include "cpu_surface.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// errCPUDeferred is a nonblocking refusal: no pixels were transferred and
// no new frame may be published. The target will become writable after native
// event dispatch (for example, a compositor buffer release).
var errCPUDeferred = errors.New("CPU presentation deferred")

// cpuSurface separates presentation of opaque pixels from scene rasterization.
// Submit must complete source reads before returning; the canvas may be reused.
// A busy asynchronous target returns errCPUDeferred without staging pixels.
type cpuSurface interface {
	name() string
	size() (int, int, bool)
	submit(*ownraster.Surface, []image.Rectangle) error
	read(*ownraster.Surface) error
	close()
}

type nativeCPUSurface struct {
	handle *C.VoaCPUSurface
	rects  []C.VoaDamage
}

func (p *nativeCPUSurface) name() string { return C.GoString(C.voa_cpu_name(p.handle)) }
func (p *nativeCPUSurface) size() (int, int, bool) {
	var w, h C.int
	ok := C.voa_cpu_size(p.handle, &w, &h) != 0
	return int(w), int(h), ok
}
func (p *nativeCPUSurface) submit(s *ownraster.Surface, rects []image.Rectangle) error {
	p.rects = p.rects[:0]
	for _, r := range rects {
		p.rects = append(p.rects, C.VoaDamage{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())})
	}
	if len(p.rects) == 0 {
		return nil
	}
	if C.voa_cpu_submit(p.handle, (*C.uint32_t)(unsafe.Pointer(&s.Pixels[0])), C.int(s.W), C.int(s.H), &p.rects[0], C.int(len(p.rects))) == 0 {
		return renderError{fmt.Errorf("%s presentation failed", p.name())}
	}
	return nil
}
func (p *nativeCPUSurface) read(s *ownraster.Surface) error {
	if C.voa_cpu_read(p.handle, (*C.uint32_t)(unsafe.Pointer(&s.Pixels[0])), C.int(s.W), C.int(s.H)) == 0 {
		return fmt.Errorf("%s readback failed", p.name())
	}
	// The native drawable is opaque; X11 depth 24 and Win32 DIB reserve the high byte.
	for i := range s.Pixels {
		s.Pixels[i] |= 0xff000000
	}
	return nil
}
func (p *nativeCPUSurface) close() {
	if p.handle != nil {
		C.voa_cpu_close(p.handle)
		p.handle = nil
	}
}

// A presentation can be invalidated even if every source pixel is unchanged
// (exposure, restoration or resize). The next successful submit must be full.
type cpuPresentation struct {
	target cpuSurface
	valid  bool
	w, h   int
	full   [1]image.Rectangle
}

func (p *cpuPresentation) invalidate() { p.valid = false }
func (p *cpuPresentation) submit(s *ownraster.Surface, dirty []image.Rectangle) (int, error) {
	if s == nil || s.W <= 0 || s.H <= 0 || s.W > 16384 || s.H > 16384 || int64(s.W)*int64(s.H) > 32<<20 || len(s.Pixels) != s.W*s.H {
		p.invalidate()
		return 0, fmt.Errorf("invalid CPU surface")
	}
	bounds := image.Rect(0, 0, s.W, s.H)
	for _, r := range dirty {
		if r.Empty() || !r.In(bounds) {
			p.invalidate()
			return 0, fmt.Errorf("invalid CPU damage %v", r)
		}
	}
	if !p.valid || p.w != s.W || p.h != s.H {
		p.full[0] = bounds
		dirty = p.full[:]
	}
	pixels := 0
	for _, r := range dirty {
		pixels += r.Dx() * r.Dy()
	}
	if len(dirty) == 0 {
		return 0, nil
	}
	if err := p.target.submit(s, dirty); err != nil {
		p.invalidate()
		return 0, err
	}
	if target, ok := p.target.(interface{ transferredPixels() int }); ok {
		// A rotating compositor slot can require more copies than the
		// visible damage. Report actual transferred source pixels.
		pixels = target.transferredPixels()
		if pixels < 1 || pixels > s.W*s.H {
			p.invalidate()
			return 0, fmt.Errorf("invalid native transfer count")
		}
	}
	p.valid = true
	p.w, p.h = s.W, s.H
	return pixels, nil
}
func (p *cpuPresentation) capture(path string, w, h int) error {
	s := ownraster.New(w, h)
	if err := p.target.read(s); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, s.Image()); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
