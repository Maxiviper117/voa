package rendergeo

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"image"
	"math"
)

// ShapeEncoder owns phase-exact coverage and the stable shape group stream
// shared by desktop and mobile. Native presentation does not participate.
type ShapeEncoder struct {
	coverage  CoverageCache
	Group     uint32
	Clipped   bool
	ClipCount uint64
}

// Reset starts a prepared scene but preserves the bounded coverage cache.
func (s *ShapeEncoder) Reset() { s.Group = 0; s.Clipped = false; s.ClipCount = 0 }

// Append integrates one shape into the canonical quad stream. TrackClip
// includes explicit viewport clips when the GPU tracks clipping per layer.
func (s *ShapeEncoder) Append(vertices []Vertex, indices []Index, shape Shape, viewport image.Rectangle, nodeClip *scene.Rect, pose *LayerPose, trackClip bool) ([]Vertex, []Index) {
	b, r, width := shape.Bounds, shape.Radius, shape.Width
	if !ValidCoverage(ownraster.Rect(b), r, width) {
		return vertices, indices
	}
	s.Group++
	clip := viewport
	if nodeClip != nil {
		clip = clip.Intersect(TextPixelClip(*nodeClip))
	}
	opacity := 1.0
	var batch CoverageBatch
	if pose != nil {
		if pose.Scale == 0 || pose.Opacity <= 0 {
			return vertices, indices
		}
		opacity = max(0, min(1, pose.Opacity))
		p := pose
		tr := ownraster.ShapeTransform{Center: ownraster.Point{X: p.Node.Bounds.X + p.Node.Bounds.W/2, Y: p.Node.Bounds.Y + p.Node.Bounds.H/2}, X: p.X, Y: p.Y, Scale: p.Scale, Angle: p.Angle}
		batch = s.coverage.Transformed(ownraster.Rect(b), r, width, tr, clip)
	} else {
		batch = s.coverage.Static(ownraster.Rect(b), r, width, clip)
		if batch.Clipped {
			s.Clipped = true
		}
		if trackClip && (nodeClip != nil || batch.Clipped) {
			s.ClipCount++
		}
	}
	group := float64(s.Group&0xffffff) / 16777216
	for _, run := range batch.Runs {
		col, alpha := CoveredColor(run.Outer, run.Inner, uint32(shape.Stroke), uint32(shape.Background))
		alpha = uint8(math.Round(float64(alpha) * opacity))
		rect := run.Rect.Add(batch.Offset)
		if rect.Empty() || alpha == 0 {
			continue
		}
		vertices, indices = AppendQuad(vertices, indices, float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Max.X), float64(rect.Max.Y), group, 1, group, 1, col, alpha)
	}
	return vertices, indices
}

// RerasterNeeded selects transformed coverage for fractional, scaled, rotated
// or clipped movement, rather than stretching old coverage samples.
func RerasterNeeded(clipped bool, p LayerPose) bool {
	return p.Scale != 1 || p.Angle != 0 || p.X != math.Trunc(p.X) || p.Y != math.Trunc(p.Y) || (clipped && (p.X != 0 || p.Y != 0))
}
