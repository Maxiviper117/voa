//go:build !android && (linux || (windows && amd64))

package platform

import (
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"image"
)

type shapeCoverageState struct {
	vectorReference bool // Test-only baseline; normal rendering always uses coverage.
	rendergeo.ShapeEncoder
	clippedLayers map[*Node]bool
	clip          *Rect
	pose          *LayerPose
	motionV       []rendergeo.Vertex
	motionI       []rendergeo.Index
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

func (a *AtlasRenderer) coveredShape(b Rect, r, width float64, stroke, bg Color) {
	st := &a.shapeCoverage
	a.solid, a.solidIndices = st.Append(a.solid, a.solidIndices, rendergeo.Shape{Bounds: b, Radius: r, Width: width, Stroke: stroke, Background: bg}, image.Rect(0, 0, a.w.Width, a.w.Height), st.clip, st.pose, st.clippedLayers != nil)
}

// Integer translations and opacity can reuse rasterized coverage without
// changing its sampling phase. Fractional movement, rotation and scale must
// integrate the transformed geometry instead of stretching its old pixels.
func (a *AtlasRenderer) rerasterShapePose(p LayerPose) bool {
	clipped := a.shapeCoverage.Clipped
	if a.w != nil && a.w.vulkan != nil && !a.vkGeometry.reference && a.shapeCoverage.clippedLayers != nil {
		clipped = a.shapeCoverage.clippedLayers[p.Node]
	}
	return rendergeo.RerasterNeeded(clipped, p)
}

func (a *AtlasRenderer) coveragePose(p LayerPose) ([]rendergeo.Vertex, []rendergeo.Index) {
	st := &a.shapeCoverage
	liveV, liveI := a.solid, a.solidIndices
	a.solid, a.solidIndices = st.motionV[:0], st.motionI[:0]
	st.pose = &p
	liveGroup := st.Group
	st.Group = 0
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
	st.Group = liveGroup
	st.motionV, st.motionI = a.solid, a.solidIndices
	a.solid, a.solidIndices = liveV, liveI
	return st.motionV, st.motionI
}

func (a *AtlasRenderer) resetShapeClipping() {
	st := &a.shapeCoverage
	st.Reset()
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
