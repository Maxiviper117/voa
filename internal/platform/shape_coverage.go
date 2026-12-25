//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"

import (
	"image"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// Keep coverage geometry independent of paint; reusable masks for common
// controls have no dependence on colors, UI state, or glyph atlas capacity.
type coverageCacheKey struct {
	x, y, w, h, r, border float64
	clip                  image.Rectangle
}
type shapeCoverageState struct {
	vectorReference bool   // Test-only baseline; normal rendering always uses coverage.
	group           uint32 // stable shape identifier in the otherwise unused solid UVs
	scratch         ownraster.CoverageScratch
	runs            []ownraster.CoverageRect
	cache           map[coverageCacheKey][]ownraster.CoverageRect
	cachedRects     int
	clipped         bool
	clipCount       uint64
	clippedLayers   map[*Node]bool
	clip            *Rect
	pose            *LayerPose
	motionV         []C.GPUVertex
	motionI         []C.int
}

const maxCoverageEntries = 512
const maxCoverageRects = 65536

func (a *AtlasRenderer) fill(b Rect, r float64, col Color) {
	if a.w == nil || a.shapeCoverage.vectorReference {
		a.vectorFill(b, r, col)
		return
	}
	a.coveredShape(b, r, 0, col, 0)
}
func (a *AtlasRenderer) border(b Rect, r, width float64, stroke, bg Color) {
	if a.w == nil || a.shapeCoverage.vectorReference {
		a.vectorBorder(b, r, width, stroke, bg)
		return
	}
	a.coveredShape(b, r, width, stroke, bg)
}

func validCoverageBounds(b Rect, r, width float64) bool {
	for _, v := range []float64{b.X, b.Y, b.W, b.H, r, width} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1<<30 {
			return false
		}
	}
	return b.W > 0 && b.H > 0 && width >= 0
}

func (a *AtlasRenderer) coveredQuad(r image.Rectangle, col Color, alpha uint8) {
	if r.Empty() || alpha == 0 {
		return
	}
	x0, y0, x1, y1 := float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)
	base := C.int(len(a.solid))
	// Untextured geometry ignores UVs. Blend2D uses this private tag
	// to retain one tile command per original shape, not per pixel run.
	group := float64(a.shapeCoverage.group&0xffffff) / 16777216
	v0, v1, v2, v3 := vertex(x0, y0, group, 1, col), vertex(x1, y0, group, 1, col), vertex(x1, y1, group, 1, col), vertex(x0, y1, group, 1, col)
	v0.color.a, v1.color.a, v2.color.a, v3.color.a = channel(alpha), channel(alpha), channel(alpha), channel(alpha)
	a.solid = append(a.solid, v0, v1, v2, v3)
	a.solidIndices = append(a.solidIndices, base, base+1, base+2, base, base+2, base+3)
}

func coveredColor(outer, inner uint8, stroke, bg Color) (Color, uint8) {
	if outer == 0 {
		return 0, 0
	}
	if inner == 0 {
		return stroke, outer
	}
	if bg == 0 {
		return stroke, outer - inner
	}
	if inner == outer {
		return bg, outer
	}
	// The ring and inner fill share the same pixel. Combine their disjoint
	// contributions before source-over, avoiding a dark or translucent seam.
	mix := func(shift uint) uint32 {
		o, i := uint32(outer), uint32(inner)
		s, b := uint32(stroke>>shift)&255, uint32(bg>>shift)&255
		return (s*(o-i) + b*i + o/2) / o
	}
	return Color(mix(16)<<16 | mix(8)<<8 | mix(0)), outer
}

func (a *AtlasRenderer) coveredShape(b Rect, r, width float64, stroke, bg Color) {
	if !validCoverageBounds(b, r, width) {
		return
	}
	r = max(0, min(r, b.W/2, b.H/2))
	st := &a.shapeCoverage
	st.group++
	clip := image.Rect(0, 0, a.w.Width, a.w.Height)
	if st.clip != nil {
		clip = clip.Intersect(textPixelClip(*st.clip))
	}
	opacity := 1.0
	var offset image.Point
	var runs []ownraster.CoverageRect
	if p := st.pose; p != nil {
		if p.Scale == 0 || p.Opacity <= 0 {
			return
		}
		opacity = max(0, min(1, p.Opacity))
		tr := ownraster.ShapeTransform{
			Center: ownraster.Point{X: p.Node.Bounds.X + p.Node.Bounds.W/2, Y: p.Node.Bounds.Y + p.Node.Bounds.H/2},
			X:      p.X, Y: p.Y, Scale: p.Scale, Angle: p.Angle,
		}
		st.runs = st.scratch.RoundedCoverage(st.runs, ownraster.Rect(b), r, width, tr, clip)
		runs = st.runs
	} else {
		minX, minY, maxX, maxY := int(math.Floor(b.X)), int(math.Floor(b.Y)), int(math.Ceil(b.X+b.W)), int(math.Ceil(b.Y+b.H))
		extent := image.Rect(minX, minY, maxX, maxY)
		if extent.Intersect(clip) != extent {
			st.clipped = true
		}
		if st.clippedLayers != nil && (st.clip != nil || extent.Intersect(clip) != extent) {
			st.clipCount++
		}
		if extent.Intersect(clip).Empty() {
			return
		}
		// Preserve the fast, perfectly aligned opaque-quad case.
		if width == 0 && r == 0 && b.X == float64(minX) && b.Y == float64(minY) && b.X+b.W == float64(maxX) && b.Y+b.H == float64(maxY) {
			a.coveredQuad(extent.Intersect(clip), stroke, 255)
			return
		}
		offset = extent.Min
		relclip := extent.Intersect(clip).Sub(offset)
		x, y := b.X-float64(minX), b.Y-float64(minY)
		key := coverageCacheKey{x: x, y: y, w: b.W, h: b.H, r: r, border: width, clip: relclip}
		if found, ok := st.cache[key]; ok {
			runs = found
		} else {
			st.runs = st.scratch.RoundedCoverage(st.runs, ownraster.Rect{X: x, Y: y, W: b.W, H: b.H}, r, width, ownraster.ShapeTransform{Scale: 1}, relclip)
			runs = st.runs
			if len(runs) <= maxCoverageRects {
				if st.cache == nil {
					st.cache = make(map[coverageCacheKey][]ownraster.CoverageRect)
				}
				if len(st.cache) >= maxCoverageEntries || st.cachedRects+len(runs) > maxCoverageRects {
					clear(st.cache)
					st.cachedRects = 0
				}
				copyRuns := append([]ownraster.CoverageRect(nil), runs...)
				st.cache[key] = copyRuns
				st.cachedRects += len(copyRuns)
			}
		}
	}
	for _, run := range runs {
		col, alpha := coveredColor(run.Outer, run.Inner, stroke, bg)
		alpha = uint8(math.Round(float64(alpha) * opacity))
		a.coveredQuad(run.Rect.Add(offset), col, alpha)
	}
}

// Integer translations and opacity can reuse rasterized coverage without
// changing its sampling phase. Fractional movement, rotation and scale must
// integrate the transformed geometry instead of stretching its old pixels.
func (a *AtlasRenderer) rerasterShapePose(p LayerPose) bool {
	clipped := a.shapeCoverage.clipped
	if a.w != nil && a.w.vulkan != nil && !a.vkGeometry.reference && a.shapeCoverage.clippedLayers != nil {
		clipped = a.shapeCoverage.clippedLayers[p.Node]
	}
	return p.Scale != 1 || p.Angle != 0 || p.X != math.Trunc(p.X) || p.Y != math.Trunc(p.Y) || (clipped && (p.X != 0 || p.Y != 0))
}

func (a *AtlasRenderer) coveragePose(p LayerPose) ([]C.GPUVertex, []C.int) {
	st := &a.shapeCoverage
	liveV, liveI := a.solid, a.solidIndices
	a.solid, a.solidIndices = st.motionV[:0], st.motionI[:0]
	st.pose = &p
	liveGroup := st.group
	st.group = 0
	f := a.w.Metrics().Scale
	var visit func(*Node)
	visit = func(n *Node) {
		a.nodeShapes(n, scaleStyle(n.Style, f))
		for _, child := range n.Children {
			visit(child)
		}
	}
	visit(p.Node)
	st.pose = nil
	st.group = liveGroup
	st.motionV, st.motionI = a.solid, a.solidIndices
	a.solid, a.solidIndices = liveV, liveI
	return st.motionV, st.motionI
}

func (a *AtlasRenderer) resetShapeClipping() {
	st := &a.shapeCoverage
	st.clipped = false
	st.clipCount = 0
	if a.w != nil && a.w.vulkan != nil {
		if st.clippedLayers == nil {
			st.clippedLayers = make(map[*Node]bool)
		} else {
			clear(st.clippedLayers)
		}
	} else {
		st.clippedLayers = nil
	}
}
