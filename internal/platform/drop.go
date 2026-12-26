//go:build !android && (linux || (windows && amd64))

package platform

/*
#cgo windows LDFLAGS: -lole32 -luuid -lshell32
#include "window_host.h"
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"slices"
	"unsafe"
)

// SetDropZones publishes the visible opt-in regions to the native OS owner.
// The legacy SDL window currently does not advertise native drop regions.
func (w *Window) SetDropZones(zones []scene.DropZone) error {
	if w.host == nil {
		return nil
	}
	if len(zones) == 0 && len(w.dropPolicy) == 0 {
		return nil
	}
	if len(zones) > 256 {
		return fmt.Errorf("native drop region capacity exceeded")
	}
	m := w.inputMetrics()
	out := make([]scene.DropZone, len(zones))
	for i, z := range zones {
		x, y := m.LogicalToNative(z.Bounds.X, z.Bounds.Y)
		width, height := m.LogicalToNative(z.Bounds.W, z.Bounds.H)
		z.Bounds = scene.Rect{X: x, Y: y, W: width, H: height}
		out[i] = z
	}
	if slices.Equal(w.dropPolicy, out) {
		return nil
	}
	if !w.host.dropZones(out) {
		return fmt.Errorf("native drop regions rejected")
	}
	w.dropPolicy = out
	return nil
}
func (h *nativeWindowHost) dropZones(zones []scene.DropZone) bool {
	if len(zones) > 256 {
		return false
	}
	if len(zones) == 0 {
		return C.voa_host_drop_zones(h.handle, nil, 0) != 0
	}
	native := make([]C.VoaDropZone, len(zones))
	for i, z := range zones {
		native[i] = C.VoaDropZone{id: C.uint64_t(z.ID), revision: C.uint64_t(z.Revision), formats: C.int(z.Formats), x: C.double(z.Bounds.X), y: C.double(z.Bounds.Y), w: C.double(z.Bounds.W), h: C.double(z.Bounds.H)}
	}
	return C.voa_host_drop_zones(h.handle, &native[0], C.size_t(len(zones))) != 0
}
func (h *nativeWindowHost) dropFixture(x, y float64, format scene.DropFormat, uriList bool, raw string) bool {
	return C.voa_host_drop_fixture(h.handle, C.double(x), C.double(y), C.int(format), boolInt(uriList), (*C.char)(unsafe.Pointer(unsafe.StringData(raw))), C.size_t(len(raw))) != 0
}

// CompleteDrop acknowledges the exact native drop after actor admission. Win32
// already returned COPY admission synchronously; X11 waits for this receipt.
func (w *Window) CompleteDrop(serial uint64, accepted bool) {
	if w.host != nil {
		w.host.dropAck(serial, accepted)
	}
}
func (h *nativeWindowHost) dropAck(serial uint64, accepted bool) bool {
	return C.voa_host_drop_ack(h.handle, C.uint64_t(serial), boolInt(accepted)) != 0
}
