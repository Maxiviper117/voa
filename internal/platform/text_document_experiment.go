//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"math"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/textdoc"
	"github.com/Maxiviper117/voa/style"
)

// DocumentViewport renders only visible logical rows from an editable
// document through the real font shaping, phase-aware glyph and own rasterizer
// paths. Soft wrapping, selection and editor input are outside this prototype.
type DocumentViewport struct {
	painter  *OwnPainter
	document *textdoc.Document
	key      fontKey
	color    uint32
	cache    *textdoc.LayoutCache[glyphRun]
	lines    []textdoc.Line
	commands []ownraster.Command
}

// DocumentViewportStats measures actual visible data and shaping work.
type DocumentViewportStats struct {
	VisibleLines, ShapedLines, GlyphCommands int
}

// NewDocumentViewport creates a renderer-owned, bounded layout cache.
// The painter and document must outlive this single-owner viewport.
func NewDocumentViewport(p *OwnPainter, d *textdoc.Document, st style.Style) *DocumentViewport {
	return &DocumentViewport{painter: p, document: d, key: fontKeyFor(st), color: uint32(st.FG), cache: textdoc.NewLayoutCache[glyphRun](128, 256*1024)}
}

// Render paints the requested viewport, using its previous line layouts when
// content revisions are unchanged. It only writes the supplied bounds.
func (v *DocumentViewport) Render(target *ownraster.Surface, first int, bounds Rect, rowHeight float64, background uint32) (DocumentViewportStats, error) {
	var st DocumentViewportStats
	if target == nil || v == nil || v.document == nil || v.painter == nil || rowHeight <= 0 || bounds.W <= 0 || bounds.H <= 0 {
		return st, fmt.Errorf("invalid document viewport")
	}
	for _, x := range []float64{rowHeight, bounds.X, bounds.Y, bounds.W, bounds.H} {
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > 1e9 {
			return st, fmt.Errorf("invalid document viewport coordinates")
		}
	}
	nrows := math.Ceil(bounds.H / rowHeight)
	if nrows > 1_000_000 {
		return st, fmt.Errorf("document viewport row budget exceeded")
	}
	rows := int(nrows)
	if e := v.painter.syncFontEpoch(); e != nil {
		return st, e
	}
	v.lines = v.document.View(v.lines[:0], first, rows)
	st.VisibleLines = len(v.lines)
	v.commands = v.commands[:0]
	clip := textPixelClip(bounds)
	for i, line := range v.lines {
		run, e := v.cache.Resolve(line, v.painter.a.fontEpoch, func(text string) (glyphRun, error) { st.ShapedLines++; return v.painter.shape(v.key, text) })
		if e != nil {
			return st, e
		}
		b := Rect{X: bounds.X, Y: bounds.Y + float64(i)*rowHeight, W: bounds.W, H: rowHeight}
		rowClip := textPixelClip(b).Intersect(clip)
		base := b.Y + b.H/2 + run.baselineOffset
		for _, g := range run.glyphs {
			key, gx, gy := glyphPosition(v.key, g, b.X, base)
			m, e := v.painter.glyph(key)
			if e != nil {
				return st, e
			}
			if m.mask != nil {
				v.commands = append(v.commands, ownraster.Command{Glyph: true, GlyphPPEM: v.key.size, Mask: m.mask, X: gx + m.left, Y: gy + m.top, Color: v.color, Clip: rowClip})
			}
		}
	}
	st.GlyphCommands = len(v.commands)
	target.Fill(ownraster.Rect{X: bounds.X, Y: bounds.Y, W: bounds.W, H: bounds.H}, background)
	target.Paint(v.commands, &v.painter.Corners)
	return st, nil
}
