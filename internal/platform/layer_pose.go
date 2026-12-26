package platform

import "github.com/Maxiviper117/voa/internal/rendergeo"

// LayerPose is the common renderer motion transform.
type LayerPose = rendergeo.LayerPose
type vertexSpan = rendergeo.Span

func staticIndices(indices []rendergeo.Index, ranges []vertexSpan) []rendergeo.Index {
	return rendergeo.StaticIndices(indices, ranges)
}
func applyPose(vertices []rendergeo.Vertex, span vertexSpan, p LayerPose) {
	rendergeo.ApplyPose(vertices, span, p)
}
