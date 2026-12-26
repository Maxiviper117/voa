package platform

import (
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"sort"
)

// LayerPose specifies a layer's transform and opacity relative to its prepared geometry.
type LayerPose struct {
	Node                        *Node
	X, Y, Scale, Angle, Opacity float64
	// Logical translates X/Y from DIPs at frame preparation; legacy
	// low-level fixtures can keep physical-pixel translations.
	Logical bool
}
type vertexSpan struct{ start, end, indexStart, indexEnd int }

func staticIndices(indices []rendergeo.Index, ranges []vertexSpan) []rendergeo.Index {
	ordered := append([]vertexSpan(nil), ranges...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].indexStart < ordered[j].indexStart })
	out := make([]rendergeo.Index, 0, len(indices))
	at := 0
	for _, r := range ordered {
		if r.indexEnd <= r.indexStart {
			continue
		}
		out = append(out, indices[at:r.indexStart]...)
		at = r.indexEnd
	}
	return append(out, indices[at:]...)
}

func applyPose(vertices []rendergeo.Vertex, span vertexSpan, p LayerPose) {
	centerX := p.Node.Bounds.X + p.Node.Bounds.W/2
	centerY := p.Node.Bounds.Y + p.Node.Bounds.H/2
	rendergeo.Apply(vertices[span.start:span.end], centerX, centerY, p.X, p.Y, p.Scale, p.Angle, p.Opacity)
}
