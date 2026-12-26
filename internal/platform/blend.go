//go:build !android && !nativeonly && blend2d && sdl3gpu && (linux || (windows && amd64))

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
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"time"
	"unsafe"
)

const hasBlend = true

type blendRenderer struct {
	handle            unsafe.Pointer
	count             int
	tiledMode, verify bool
}

func (b *blendRenderer) enabled() bool     { return b.handle != nil }
func (b *blendRenderer) workers() int      { return b.count }
func (b *blendRenderer) tiled() bool       { return b.tiledMode }
func (b *blendRenderer) verifyTiles() bool { return b.verify }
func (b *blendRenderer) enableTiles(verify bool) {
	b.tiledMode, b.verify = true, verify
	var check C.int
	if verify {
		check = 1
	}
	C.voa_blend_set_tiled(b.handle, check)
}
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
func (b *blendRenderer) draw(textured bool, v []rendergeo.Vertex, indices []rendergeo.Index) error {
	var t C.int
	if textured {
		t = 1
	}
	if C.voa_blend_draw(b.handle, t, nativeVertices(v), C.int(len(v)), nativeIndices(indices), C.int(len(indices))) != 0 {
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
	st.TileDamage, st.TileReplay = duration(timing.damage), duration(timing.replay)
	st.TileJoin, st.TileCopy = duration(timing.join), duration(timing.copy)
	st.DirtyPixels, st.DirtyTiles, st.DirectRects = int(timing.dirty_pixels), int(timing.dirty_tiles), int(timing.direct_rects)
	st.PresentationBytes = int(timing.upload_bytes)
	st.FullRepaint = int(timing.full_repaint)
	return nil
}
