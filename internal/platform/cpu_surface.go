//go:build !android && (linux || (windows && amd64))

package platform

/*
#cgo linux LDFLAGS: -lX11 -lxcb -lxcb-shm
#cgo windows LDFLAGS: -lgdi32 -luser32
#include "cpu_surface.h"
*/
import "C"

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/cpupresent"
)

// errCPUDeferred is a nonblocking refusal: no pixels were transferred and
// no new frame may be published. The target will become writable after native
// event dispatch (for example, a compositor buffer release).
var errCPUDeferred = cpupresent.ErrDeferred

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
	frame  cpupresent.Presentation
}

func (p *cpuPresentation) invalidate() { p.frame.Invalidate() }
func (p *cpuPresentation) submit(s *ownraster.Surface, dirty []image.Rectangle) (int, error) {
	return p.frame.Submit(s, dirty, func(source *ownraster.Surface, damage []image.Rectangle) (int, error) {
		if err := p.target.submit(source, damage); err != nil {
			return 0, err
		}
		if target, ok := p.target.(interface{ transferredPixels() int }); ok {
			return target.transferredPixels(), nil
		}
		return cpupresent.UnknownTransfer, nil
	})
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
