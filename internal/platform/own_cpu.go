//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"image"
	"math"
	"slices"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

type cpuMaskEntry struct {
	mask  *ownraster.Mask
	glyph bool
	ppem  float64
}
type cpuMaskRef struct {
	entry *cpuMaskEntry
	src   ownraster.Rect
}
type ownCPU struct {
	static         *ownraster.DisplayList
	staticNodes    []*Node
	movingVertices []C.GPUVertex
	canvas         *ownraster.RetainedCanvas
	refs, lastRefs []cpuMaskRef
	spans          []ownraster.PixelSpan
	maskBytes      int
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
	canvas, e := ownraster.NewRetainedCanvas(a.w.Width, a.w.Height)
	if e != nil {
		return e
	}
	a.own = &ownCPU{canvas: canvas}
	return nil
}

// OwnCPU reports whether Voa rasterizes the full frame itself.
func (a *AtlasRenderer) OwnCPU() bool { return a.own != nil }

func (a *AtlasRenderer) storeCPUMask(k atlasKey, e atlasEntry, pixels *C.uint32_t) (atlasEntry, error) {
	o := a.own
	bytes := e.w * e.h
	if e.w <= 0 || e.h <= 0 || e.w > 16384 || e.h > 16384 || bytes > 32<<20 {
		return e, fmt.Errorf("invalid CPU glyph/icon mask")
	}
	data := unsafe.Slice(pixels, bytes)
	coverage := make([]uint8, bytes)
	for i, v := range data {
		coverage[i] = uint8(v >> 24)
	}
	e.cpu = &cpuMaskEntry{mask: ownraster.NewMask(e.w, e.h, coverage), glyph: k.kind == "glyph", ppem: k.size}
	// The active and previous display lists hold immutable mask pointers.
	// Dropping cache entries never invalidates either retained frame.
	cost := e.cpu.mask.StorageBytes()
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
func (o *ownCPU) resize(w, h int) error {
	canvas, e := ownraster.NewRetainedCanvas(w, h)
	if e != nil {
		return e
	}
	o.canvas = canvas
	o.invalidateStatic()
	return nil
}
func (o *ownCPU) resetRefs() { clear(o.refs); o.refs = o.refs[:0] }
func (o *ownCPU) register(base int, entry *cpuMaskEntry, src ownraster.Rect) {
	i := base / 4
	if len(o.refs) <= i {
		o.refs = append(o.refs, make([]cpuMaskRef, i+1-len(o.refs))...)
	}
	o.refs[i] = cpuMaskRef{entry: entry, src: src}
}
func (o *ownCPU) sameRefs() bool { return slices.Equal(o.refs, o.lastRefs) }
func (o *ownCPU) rememberRefs()  { clear(o.lastRefs); o.lastRefs = append(o.lastRefs[:0], o.refs...) }

func ownChannel(c C.ColorChannel) uint8 { return uint8(math.Round(float64(c) * 255 / C.channelMax)) }
func ownColor(v C.GPUVertex) uint32 {
	return uint32(ownChannel(v.color.r))<<16 | uint32(ownChannel(v.color.g))<<8 | uint32(ownChannel(v.color.b))
}
func ownPoint(v C.GPUVertex) ownraster.Point {
	return ownraster.Point{X: float64(v.position.x), Y: float64(v.position.y)}
}

func (o *ownCPU) draw(texture bool, vertices []C.GPUVertex, indices []C.int) error {
	return o.drawRange(texture, vertices, indices, 0)
}
func (o *ownCPU) drawRange(texture bool, vertices []C.GPUVertex, indices []C.int, offset int) error {
	if len(indices)%6 != 0 {
		return fmt.Errorf("own CPU expected quad geometry")
	}
	o.spans = o.spans[:0]
	var group C.float
	flush := func() {
		if len(o.spans) > 0 {
			o.canvas.AddSpans(o.spans)
			o.spans = o.spans[:0]
		}
	}
	for i := 0; i < len(indices); i += 6 {
		globalBase := int(indices[i])
		base := globalBase - offset
		if base < 0 || base+3 >= len(vertices) {
			return fmt.Errorf("own CPU invalid quad index")
		}
		if int(indices[i+1]) != globalBase+1 || int(indices[i+2]) != globalBase+2 || indices[i+3] != indices[i] || int(indices[i+4]) != globalBase+2 || int(indices[i+5]) != globalBase+3 {
			return fmt.Errorf("own CPU received non-quad geometry")
		}
		v0, v1, v3 := vertices[base], vertices[base+1], vertices[base+3]
		color, alpha := ownColor(v0), ownChannel(v0.color.a)
		if alpha == 0 {
			continue
		}
		if texture {
			if globalBase/4 >= len(o.refs) || o.refs[globalBase/4].entry == nil {
				return fmt.Errorf("own CPU missing retained mask")
			}
			ref := o.refs[globalBase/4]
			if e := o.canvas.AddMask(ownraster.MaskPaint{Mask: ref.entry.mask, Src: ref.src, P0: ownPoint(v0), P1: ownPoint(v1), P3: ownPoint(v3), Color: color, Opacity: alpha, Glyph: ref.entry.glyph, PPEM: ref.entry.ppem}); e != nil {
				return e
			}
			continue
		}
		// Quality shape rasterization produces axis-aligned, constant
		// coverage quads. Moving shapes are re-integrated before this call.
		x0, y0, x1, y1 := float64(v0.position.x), float64(v0.position.y), float64(v1.position.x), float64(v3.position.y)
		if x0 != math.Trunc(x0) || y0 != math.Trunc(y0) || x1 != math.Trunc(x1) || y1 != math.Trunc(y1) || v1.position.y != v0.position.y || v3.position.x != v0.position.x {
			return fmt.Errorf("own CPU received non-device-aligned coverage run")
		}
		if len(o.spans) > 0 && group != v0.tex_coord.x {
			flush()
		}
		group = v0.tex_coord.x
		o.spans = append(o.spans, ownraster.PixelSpan{Rect: image.Rect(int(x0), int(y0), int(x1), int(y1)), Color: color, Alpha: alpha})
	}
	flush()
	return nil
}
func (o *ownCPU) invalidateStatic() {
	o.static = nil
	clear(o.staticNodes)
	o.staticNodes = o.staticNodes[:0]
}

func (a *AtlasRenderer) drawOwnMotion(poses []LayerPose, solids, text []vertexSpan, st *AtlasStats, start motionClock) error {
	o := a.own
	o.canvas.Begin()
	matches := o.static != nil && len(o.staticNodes) == len(poses)
	if matches {
		for i, p := range poses {
			if o.staticNodes[i] != p.Node {
				matches = false
				break
			}
		}
	}
	if !matches {
		o.invalidateStatic()
		if e := o.draw(false, a.solid, staticIndices(a.solidIndices, solids)); e != nil {
			return e
		}
		if e := o.draw(true, a.textured, staticIndices(a.texturedIndices, text)); e != nil {
			return e
		}
		o.static = o.canvas.Freeze()
		for _, p := range poses {
			o.staticNodes = append(o.staticNodes, p.Node)
		}
		o.canvas.Begin()
	}
	o.canvas.AppendFrozen(o.static)
	st.GeometryCalls = 2
	for i, p := range poses {
		r, t := solids[i], text[i]
		if a.rerasterShapePose(p) {
			v, indices := a.coveragePose(p)
			if e := o.draw(false, v, indices); e != nil {
				return e
			}
		} else if r.end > r.start {
			o.movingVertices = append(o.movingVertices[:0], a.solid[r.start:r.end]...)
			applyPose(o.movingVertices, vertexSpan{start: 0, end: len(o.movingVertices)}, p)
			if e := o.drawRange(false, o.movingVertices, a.solidIndices[r.indexStart:r.indexEnd], r.start); e != nil {
				return e
			}
		}
		if t.end > t.start {
			o.movingVertices = append(o.movingVertices[:0], a.textured[t.start:t.end]...)
			applyPose(o.movingVertices, vertexSpan{start: 0, end: len(o.movingVertices)}, p)
			if e := o.drawRange(true, o.movingVertices, a.texturedIndices[t.indexStart:t.indexEnd], t.start); e != nil {
				return e
			}
		}
		st.GeometryCalls += 2
	}
	st.Prepare = start.elapsed()
	return o.finish(a.w, st)
}

func (o *ownCPU) finish(w *Window, st *AtlasStats) error {
	start := time.Now()
	result := o.canvas.Render()
	st.RasterEnd = time.Since(start)
	st.TileReplay = st.RasterEnd
	st.DirtyTiles = result.Tiles
	if result.Full {
		st.FullRepaint = 1
	}
	start = time.Now()
	if w.cpuPresent != nil {
		pixels, err := w.cpuPresent.submit(o.canvas.Surface, result.Dirty)
		st.Present = time.Since(start)
		st.DirtyPixels = pixels
		st.PresentationBytes = 4 * pixels
		return err
	}
	if C.voa_SetTextureBlendMode(w.t, 0) != 0 {
		return sdlError("own CPU texture mode")
	}
	s := o.canvas.Surface
	for _, r := range result.Dirty {
		if r.Empty() {
			continue
		}
		rect := C.NativeRect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())}
		if C.voa_UpdateTexture(w.t, unsafe.Pointer(&rect), unsafe.Pointer(&s.Pixels[r.Min.Y*s.W+r.Min.X]), C.int(4*s.W)) != 0 {
			return sdlError("own CPU framebuffer upload")
		}
		st.DirtyPixels += r.Dx() * r.Dy()
		st.PresentationBytes += 4 * r.Dx() * r.Dy()
	}
	st.TextureUpload = time.Since(start)
	start = time.Now()
	// SDL only copies the retained, fully composited opaque pixel buffer.
	if C.voa_RenderCopy(w.r, w.t, nil, nil) != 0 {
		return sdlError("own CPU framebuffer copy")
	}
	st.SDLDraw = time.Since(start)
	return nil
}
