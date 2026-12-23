//go:build blend2d && sdl3gpu && (linux || (windows && amd64))

package platform

/*
#cgo CXXFLAGS: -std=c++17
#cgo LDFLAGS: -lblend2d -lstdc++
#include "native.h"
#include "blend_bridge.h"
*/
import "C"

import (
	"fmt"
	"time"
	"unsafe"
)

type blendRenderer struct {
	handle unsafe.Pointer
	count  int
}

func (b *blendRenderer) enabled() bool { return b.handle != nil }
func (b *blendRenderer) workers() int  { return b.count }
func (b *blendRenderer) open(w *Window, workers int) error {
	if b.enabled() {
		return fmt.Errorf("Blend2D already selected")
	}
	b.handle = C.voa_blend_open(C.int(w.Width), C.int(w.Height), C.int(workers))
	if b.handle == nil {
		return fmt.Errorf("Blend2D initialization failed")
	}
	b.count = workers
	return nil
}
func (b *blendRenderer) close() { C.voa_blend_close(b.handle); b.handle = nil; b.count = 0 }
func (b *blendRenderer) upload(x, y, w, h int, pixels unsafe.Pointer) error {
	if C.voa_blend_upload(b.handle, C.int(x), C.int(y), C.int(w), C.int(h), pixels) != 0 {
		return fmt.Errorf("Blend2D atlas update failed")
	}
	return nil
}
func (b *blendRenderer) begin() error {
	if C.voa_blend_begin(b.handle) != 0 {
		return fmt.Errorf("Blend2D frame initialization failed")
	}
	return nil
}
func (b *blendRenderer) draw(textured bool, v []C.GPUVertex, indices []C.int) error {
	var t C.int
	if textured {
		t = 1
	}
	if C.voa_blend_draw(b.handle, t, &v[0], C.int(len(v)), &indices[0], C.int(len(indices))) != 0 {
		return fmt.Errorf("Blend2D geometry failed")
	}
	return nil
}
func (b *blendRenderer) finish(w *Window, st *AtlasStats) error {
	var timing C.VoaBlendTimings
	if C.voa_blend_finish(b.handle, w.r, w.t, &timing) != 0 {
		return fmt.Errorf("Blend2D presentation failed: %s", C.GoString(C.SDL_GetError()))
	}
	frequency := float64(C.SDL_GetPerformanceFrequency())
	duration := func(ticks C.Uint64) time.Duration {
		return time.Duration(float64(ticks) * float64(time.Second) / frequency)
	}
	st.RasterEnd, st.TextureUpload = duration(timing.end), duration(timing.upload)
	st.SDLDraw, st.SDLFlush = duration(timing.draw), duration(timing.flush)
	return nil
}
