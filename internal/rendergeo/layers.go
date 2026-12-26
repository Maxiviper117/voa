package rendergeo

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"math"
	"sort"
)

// LayerPose specifies a transform and opacity relative to prepared geometry.
type LayerPose struct {
	Node                        *scene.Node
	X, Y, Scale, Angle, Opacity float64
	// Logical translations are converted by the host before rendering.
	Logical bool
}

// Span addresses one node's geometry and index ranges in a prepared stream.
type Span struct{ Start, End, IndexStart, IndexEnd int }

// Valid checks the span before slicing renderer-owned buffers.
func (s Span) Valid(nv, ni int) bool {
	return s.Start >= 0 && s.Start <= s.End && s.End <= nv && s.IndexStart >= 0 && s.IndexStart <= s.IndexEnd && s.IndexEnd <= ni
}

// StaticIndices excludes moving layers from a prepared index stream.
// Callers admit only nonoverlapping ranges in the stream.
func StaticIndices(indices []Index, ranges []Span) []Index {
	ordered := append([]Span(nil), ranges...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].IndexStart < ordered[j].IndexStart })
	out := make([]Index, 0, len(indices))
	at := 0
	for _, r := range ordered {
		if r.IndexEnd <= r.IndexStart {
			continue
		}
		out = append(out, indices[at:r.IndexStart]...)
		at = r.IndexEnd
	}
	return append(out, indices[at:]...)
}

// ApplyPose applies a layer's transform about its node's physical center.
func ApplyPose(vertices []Vertex, span Span, p LayerPose) {
	centerX := p.Node.Bounds.X + p.Node.Bounds.W/2
	centerY := p.Node.Bounds.Y + p.Node.Bounds.H/2
	Apply(vertices[span.Start:span.End], centerX, centerY, p.X, p.Y, p.Scale, p.Angle, p.Opacity)
}

func validateLayers(poses []LayerPose, solid, text []Span, nsv, nsi, ntv, nti int) error {
	if len(poses) != len(solid) || len(poses) != len(text) {
		return fmt.Errorf("CPU motion range count mismatch")
	}
	for i, p := range poses {
		if p.Node == nil || p.Scale < 0 || !finitePose(p) || !solid[i].Valid(nsv, nsi) || !text[i].Valid(ntv, nti) {
			return fmt.Errorf("invalid CPU motion range")
		}
		for j := 0; j < i; j++ {
			for _, pair := range [][2]Span{{solid[j], solid[i]}, {text[j], text[i]}} {
				a, b := pair[0], pair[1]
				if a.Start < b.End && b.Start < a.End || a.IndexStart < b.IndexEnd && b.IndexStart < a.IndexEnd {
					return fmt.Errorf("overlapping CPU motion ranges")
				}
			}
		}
	}
	return nil
}

func finitePose(p LayerPose) bool {
	for _, v := range []float64{p.X, p.Y, p.Scale, p.Angle, p.Opacity} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
