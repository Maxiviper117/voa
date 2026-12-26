//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/platform/textmask"
)

type cpuMaskEntry = rendergeo.MaskEntry
type ownCPU struct {
	*rendergeo.CPUFrame
	maskBytes int
}

const cpuMaskBudget = 24 << 20
const cpuMaskEntries = 4096

// UseOwnCPU selects Voa's own retained software renderer. Presentation uses
// a native CPU surface when available, otherwise SDL. No shape or glyph
// geometry is sent to SDL or Blend2D for rasterization.
func (a *AtlasRenderer) UseOwnCPU() error {
	if a.ready || len(a.entries) != 0 || a.blend.enabled() {
		return fmt.Errorf("select own CPU before preparing a scene")
	}
	if a.w == nil || a.w.accelerated {
		return fmt.Errorf("own CPU requires a software window")
	}
	frame, e := rendergeo.NewCPUFrame(a.w.Width, a.w.Height)
	if e != nil {
		return e
	}
	a.own = &ownCPU{CPUFrame: frame}
	return nil
}

// OwnCPU reports whether Voa rasterizes the full frame itself.
func (a *AtlasRenderer) OwnCPU() bool { return a.own != nil }

func (a *AtlasRenderer) storeCPUMask(k atlasKey, e atlasEntry, pixels *C.uint32_t) (atlasEntry, error) {
	o := a.own
	bytes, err := textmask.Dimensions(e.w, e.h)
	if err != nil || bytes == 0 || pixels == nil {
		return e, fmt.Errorf("invalid CPU glyph/icon mask")
	}
	mask, err := textmask.ARGB(e.w, e.h, unsafe.Slice((*uint32)(unsafe.Pointer(pixels)), bytes))
	if err != nil {
		return e, err
	}
	e.cpu = &cpuMaskEntry{Mask: mask, Glyph: k.kind == "glyph", PPEM: k.size}
	// The active and previous display lists hold immutable mask pointers.
	// Dropping cache entries never invalidates either retained frame.
	cost := e.cpu.Mask.StorageBytes()
	if len(a.entries) >= cpuMaskEntries || o.maskBytes+cost > cpuMaskBudget {
		clear(a.entries)
		o.maskBytes = 0
	}
	if cost <= cpuMaskBudget {
		a.entries[k] = e
		o.maskBytes += cost
	}
	a.stats.CPUAtlasBytes += bytes
	if k.kind == "icon" {
		a.stats.NewIcons++
	} else {
		a.stats.NewGlyphs++
	}
	return e, nil
}
func (a *AtlasRenderer) drawOwnMotion(poses []LayerPose, solids, text []vertexSpan, st *AtlasStats, start motionClock) error {
	calls, e := a.own.DrawMotion(poses, solids, text, a.solid, a.solidIndices, a.textured, a.texturedIndices, func(p rendergeo.LayerPose) ([]rendergeo.Vertex, []rendergeo.Index, bool) {
		if !a.rerasterShapePose(p) {
			return nil, nil, false
		}
		v, i := a.coveragePose(p)
		return v, i, true
	})
	if e != nil {
		return e
	}
	st.GeometryCalls = calls
	st.Prepare = start.elapsed()
	return a.own.finish(a.w, st)
}

func (o *ownCPU) finish(w *Window, st *AtlasStats) error {
	start := time.Now()
	result := o.Canvas().Render()
	st.RasterEnd = time.Since(start)
	st.TileReplay = st.RasterEnd
	st.DirtyTiles = result.Tiles
	if result.Full {
		st.FullRepaint = 1
	}
	start = time.Now()
	if w.cpuPresent != nil {
		pixels, err := w.cpuPresent.submit(o.Canvas().Surface, result.Dirty)
		st.Present = time.Since(start)
		st.DirtyPixels = pixels
		st.PresentationBytes = 4 * pixels
		if errors.Is(err, errCPUDeferred) {
			st.Deferred = true
			return nil
		}
		return err
	}
	return o.finishLegacy(w, st, result.Dirty, start)
}
