//go:build linux || (windows && amd64)

package platform

import (
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"image"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

type shapeCoverageState struct {
	vectorReference bool   // Test-only baseline; normal rendering always uses coverage.
	group           uint32 // stable shape identifier in the otherwise unused solid UVs
	coverage        rendergeo.CoverageCache
	clipped         bool
	clipCount       uint64
	clippedLayers   map[*Node]bool
	clip            *Rect
	pose            *LayerPose
	motionV         []rendergeo.Vertex
	motionI         []rendergeo.Index
}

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

func (a *AtlasRenderer) coveredQuad(r image.Rectangle, col Color, alpha uint8) {
	if r.Empty() || alpha == 0 {
		return
	}
	x0, y0, x1, y1 := float64(r.Min.X), float64(r.Min.Y), float64(r.Max.X), float64(r.Max.Y)
	base := rendergeo.Index(len(a.solid))
	// Untextured geometry ignores UVs. Blend2D uses this private tag
	// to retain one tile command per original shape, not per pixel run.
	group := float64(a.shapeCoverage.group&0xffffff) / 16777216
	v0, v1, v2, v3 := vertex(x0, y0, group, 1, col), vertex(x1, y0, group, 1, col), vertex(x1, y1, group, 1, col), vertex(x0, y1, group, 1, col)
	v0.Color.A, v1.Color.A, v2.Color.A, v3.Color.A = channel(alpha), channel(alpha), channel(alpha), channel(alpha)
	a.solid = append(a.solid, v0, v1, v2, v3)
	a.solidIndices = append(a.solidIndices, base, base+1, base+2, base, base+2, base+3)
}

func (a *AtlasRenderer) coveredShape(b Rect, r, width float64, stroke, bg Color) {
	if !rendergeo.ValidCoverage(ownraster.Rect(b), r, width) {
		return
	}
	st := &a.shapeCoverage
	st.group++
	clip := image.Rect(0, 0, a.w.Width, a.w.Height)
	if st.clip != nil {
		clip = clip.Intersect(textPixelClip(*st.clip))
	}
	opacity := 1.0
	var batch rendergeo.CoverageBatch
	if p := st.pose; p != nil {
		if p.Scale == 0 || p.Opacity <= 0 {
			return
		}
		opacity = max(0, min(1, p.Opacity))
		tr := ownraster.ShapeTransform{Center: ownraster.Point{X: p.Node.Bounds.X + p.Node.Bounds.W/2, Y: p.Node.Bounds.Y + p.Node.Bounds.H/2}, X: p.X, Y: p.Y, Scale: p.Scale, Angle: p.Angle}
		batch = st.coverage.Transformed(ownraster.Rect(b), r, width, tr, clip)
	} else {
		batch = st.coverage.Static(ownraster.Rect(b), r, width, clip)
		if batch.Clipped {
			st.clipped = true
		}
		if st.clippedLayers != nil && (st.clip != nil || batch.Clipped) {
			st.clipCount++
		}
	}
	for _, run := range batch.Runs {
		col, alpha := rendergeo.CoveredColor(run.Outer, run.Inner, uint32(stroke), uint32(bg))
		alpha = uint8(math.Round(float64(alpha) * opacity))
		a.coveredQuad(run.Rect.Add(batch.Offset), Color(col), alpha)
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

func (a *AtlasRenderer) coveragePose(p LayerPose) ([]rendergeo.Vertex, []rendergeo.Index) {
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
