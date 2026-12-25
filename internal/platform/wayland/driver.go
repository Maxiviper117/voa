//go:build linux && nativewayland

// Package wayland owns the native Wayland XDG shell, shared-memory buffers,
// and owner-thread event dispatch independently of Voa's renderer.
package wayland

/*
#cgo LDFLAGS: -lwayland-client -pthread
#include <stdlib.h>
#include "host.h"
*/
import "C"

import (
	"fmt"
	"image"
	"unsafe"
)

// Host owns a Wayland connection and surface. All methods except Wake are
// owner-thread-only. Wake must be joined before Close.
type Host struct {
	h     *C.VoaWL
	rects []C.VoaWLRect
}

// Metrics describes surface-local units, real framebuffer pixels, and scale.
type Metrics struct {
	LogicalWidth, LogicalHeight, Width, Height, Scale120, Refresh int
	Suspended                                                     bool
}

// Open establishes a real Wayland connection and waits for initial configure.
func Open(title string, w, h int) (*Host, error) {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 32<<20 {
		return nil, fmt.Errorf("invalid Wayland window size")
	}
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	handle := C.voa_wl_open(name, C.int(w), C.int(h))
	if handle == nil {
		return nil, fmt.Errorf("Wayland XDG shell unavailable or initial configure failed")
	}
	return &Host{h: handle}, nil
}
func openFixture(w, h int) (*Host, error) {
	p := C.voa_wl_fixture(C.int(w), C.int(h))
	if p == nil {
		return nil, fmt.Errorf("Wayland buffer fixture unavailable")
	}
	return &Host{h: p}, nil
}

// Close destroys the surface, owned buffers, and display connection.
func (h *Host) Close() {
	if h.h != nil {
		C.voa_wl_close(h.h)
		h.h = nil
	}
}

// Metrics returns the current configured logical and physical drawable size.
func (h *Host) Metrics() (Metrics, bool) {
	var m C.VoaWLMetrics
	if h.h == nil || C.voa_wl_metrics(h.h, &m) == 0 {
		return Metrics{}, false
	}
	return Metrics{int(m.lw), int(m.lh), int(m.pw), int(m.ph), int(m.scale120), int(m.refresh), m.suspended != 0}, true
}

// Pump dispatches native events and waits for the requested bounded interval.
func (h *Host) Pump(timeout int) error {
	if h.h == nil || C.voa_wl_pump(h.h, C.int(max(0, timeout))) == 0 {
		return fmt.Errorf("Wayland connection/event pump failed")
	}
	return nil
}

// Wake wakes the owner's native event wait from another thread.
func (h *Host) Wake() bool { return h.h != nil && C.voa_wl_wake(h.h) != 0 }

// TakeWake consumes a pending cross-thread notification.
func (h *Host) TakeWake() bool { return h.h != nil && C.voa_wl_take_wake(h.h) != 0 }

// Changed observes compositor configure, scale or expose requests.
func (h *Host) Changed(consume bool) bool {
	return h.h != nil && C.voa_wl_changed(h.h, flag(consume)) != 0
}

// Closing reports a native close or terminal connection error.
func (h *Host) Closing() bool { return h.h == nil || C.voa_wl_closing(h.h) != 0 }

// Expose requests an owner-thread redraw.
func (h *Host) Expose() bool { return h.h != nil && C.voa_wl_expose(h.h) != 0 }

// Resize requests a client-selected surface-local extent. Actual compositor
// configure remains authoritative.
func (h *Host) Resize(w, height int) bool {
	return h.h != nil && w > 0 && height > 0 && w <= 16384 && height <= 16384 && C.voa_wl_resize(h.h, C.int(w), C.int(height)) != 0
}

// Submit transfers the latest source pixels into a released compositor buffer.
// Returns actual copied pixels (including stale-slot catchup), whether a frame
// was committed, and a terminal error. A busy return transfers zero pixels.
func (h *Host) Submit(pixels []uint32, w, height int, dirty []image.Rectangle) (int, bool, error) {
	if h.h == nil || w < 1 || height < 1 || w > 16384 || height > 16384 || int64(w)*int64(height) > 32<<20 || len(pixels) != w*height || len(dirty) == 0 || len(dirty) > w*height {
		return 0, false, fmt.Errorf("invalid Wayland framebuffer")
	}
	h.rects = h.rects[:0]
	bounds := image.Rect(0, 0, w, height)
	for _, r := range dirty {
		if r.Empty() || !r.In(bounds) {
			return 0, false, fmt.Errorf("invalid Wayland framebuffer damage")
		}
		h.rects = append(h.rects, C.VoaWLRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())})
	}
	var copied C.int
	switch C.voa_wl_submit(h.h, (*C.uint32_t)(unsafe.Pointer(&pixels[0])), C.int(w), C.int(height), &h.rects[0], C.int(len(h.rects)), &copied) {
	case C.VOA_WL_COMMITTED:
		return int(copied), true, nil
	case C.VOA_WL_BUSY:
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("Wayland shared-memory submission failed")
	}
}

// Read returns the latest committed shared-memory buffer, not compositor scanout.
func (h *Host) Read(pixels []uint32, w, height int) error {
	if h.h == nil || w < 1 || height < 1 || w > 16384 || height > 16384 || int64(w)*int64(height) > 32<<20 || len(pixels) != w*height || C.voa_wl_read(h.h, (*C.uint32_t)(unsafe.Pointer(&pixels[0])), C.int(w), C.int(height)) == 0 {
		return fmt.Errorf("Wayland committed buffer readback unavailable")
	}
	return nil
}
func flag(v bool) C.int {
	if v {
		return 1
	}
	return 0
}
func (h *Host) configure(serial uint32, w, height int, suspended bool) bool {
	return C.voa_wl_fixture_configure(h.h, C.uint32_t(serial), C.int(w), C.int(height), flag(suspended)) != 0
}
func (h *Host) scale(v int) bool   { return C.voa_wl_fixture_scale(h.h, C.int(v)) != 0 }
func (h *Host) release(i int) bool { return C.voa_wl_fixture_release(h.h, C.int(i)) != 0 }
func (h *Host) lastSlot() int      { return int(C.voa_wl_fixture_last_slot(h.h)) }
func (h *Host) busy() int          { return int(C.voa_wl_fixture_busy(h.h)) }
func (h *Host) acked() uint32      { return uint32(C.voa_wl_fixture_acked(h.h)) }

// Stats measures actual buffer commits, compositor releases and copied pixels.
type Stats struct {
	Commits, Releases, Copied uint64
	Busy, Last                int
}

// Stats returns current compositor-buffer ownership counters.
func (h *Host) Stats() Stats {
	if h.h == nil {
		return Stats{}
	}
	s := C.voa_wl_stats(h.h)
	return Stats{uint64(s.commits), uint64(s.releases), uint64(s.copied), int(s.busy), int(s.last)}
}

func (h *Host) readSlot(i int, out []uint32, w, height int) bool {
	return len(out) == w*height && len(out) > 0 && C.voa_wl_fixture_read_slot(h.h, C.int(i), (*C.uint32_t)(unsafe.Pointer(&out[0])), C.int(w), C.int(height)) != 0
}
