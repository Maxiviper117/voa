//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/style"
)

// EnableExperimentalFixedPatch reserves a little geometry headroom for the
// active fixture editor. Opt-in only; not a shipping render API.
func (a *AtlasRenderer) EnableExperimentalFixedPatch() { a.expFixedPatch = true }

func experimentReserve(vertices []rendergeo.Vertex, indices []rendergeo.Index, start, vCount, iCount int) ([]rendergeo.Vertex, []rendergeo.Index) {
	vertices = append(vertices, make([]rendergeo.Vertex, vCount)...)
	for range iCount {
		indices = append(indices, rendergeo.Index(start))
	}
	return vertices, indices
}

func fitsExperimental(span vertexSpan, v []rendergeo.Vertex, i []rendergeo.Index) bool {
	return len(v) <= span.End-span.Start && len(i) <= span.IndexEnd-span.IndexStart
}
func replaceExperimental(dstV []rendergeo.Vertex, dstI []rendergeo.Index, span vertexSpan, v []rendergeo.Vertex, i []rendergeo.Index) {
	copy(dstV[span.Start:span.End], v)
	clear(dstV[span.Start+len(v) : span.End])
	for j, k := range i {
		dstI[span.IndexStart+j] = rendergeo.Index(span.Start) + k
	}
	for j := span.IndexStart + len(i); j < span.IndexEnd; j++ {
		dstI[j] = rendergeo.Index(span.Start)
	}
}

// ExperimentalPatchFixedEditor rebuilds only the focused grow/fixed-height
// editor's geometry, conserving every other prepared node and its layout.
// The caller must prove the parent allocation is content-independent. Changes
// to metrics/structure or capacity exhaustion require a full preparation.
func (a *AtlasRenderer) ExperimentalPatchFixedEditor(n *Node, label string, caret int, next style.Style) (AtlasStats, error) {
	if a.own != nil || !a.expFixedPatch || !a.ready || n == nil || n.Kind != "input" || len(n.Children) > 0 || !n.Style.Grow || n.Style.H <= 0 || n.Style.BG == 0 || next.BG == 0 || caret < 0 || caret > len([]rune(label)) {
		return AtlasStats{}, fmt.Errorf("unsupported experimental patch")
	}
	oldStyle := n.Style
	compare := next
	compare.BG = oldStyle.BG
	compare.FG = oldStyle.FG
	compare.Stroke = oldStyle.Stroke
	compare.RingColor = oldStyle.RingColor
	if compare != oldStyle {
		return AtlasStats{}, fmt.Errorf("layout or geometry change needs full prepare")
	}
	sr, sok := a.solidRanges[n]
	tr, tok := a.texturedRanges[n]
	if !sok || !tok {
		return AtlasStats{}, fmt.Errorf("missing retained ranges")
	}
	oldLabel, oldCaret := n.Label, n.Caret
	n.Label, n.Caret, n.Style = label, caret, next
	liveSolid, liveSI := a.solid, a.solidIndices
	liveText, liveTI := a.textured, a.texturedIndices
	a.solid, a.solidIndices = a.expSolidScratch[:0], a.expSolidIndexScratch[:0]
	a.textured, a.texturedIndices = a.expTextScratch[:0], a.expTextIndexScratch[:0]
	a.expFixedPatch = false
	a.stats = AtlasStats{}
	a.shapes(n)
	err := a.contents(n)
	a.expFixedPatch = true
	sv, si, tv, ti := a.solid, a.solidIndices, a.textured, a.texturedIndices
	a.expSolidScratch, a.expSolidIndexScratch = sv, si
	a.expTextScratch, a.expTextIndexScratch = tv, ti
	a.solid, a.solidIndices = liveSolid, liveSI
	a.textured, a.texturedIndices = liveText, liveTI
	a.solidRanges[n], a.texturedRanges[n] = sr, tr
	if err != nil || !fitsExperimental(sr, sv, si) || !fitsExperimental(tr, tv, ti) {
		n.Label, n.Caret, n.Style = oldLabel, oldCaret, oldStyle
		if err != nil {
			return a.stats, err
		}
		return a.stats, fmt.Errorf("experimental range capacity exceeded")
	}
	replaceExperimental(liveSolid, liveSI, sr, sv, si)
	replaceExperimental(liveText, liveTI, tr, tv, ti)
	// Glyph cache may grow; native geometry is still rendered by the same
	// existing SDL/Blend2D renderer. GPU buffer reupload is not optimized here.
	a.gpu.invalidate()
	a.expDamage.note(n.Bounds)
	if a.w.state != nil {
		a.w.state.valid = false
	}
	return a.stats, nil
}
