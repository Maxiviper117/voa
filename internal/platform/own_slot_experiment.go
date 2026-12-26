//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

// OwnSlotScratch is render-thread-owned reusable shaped glyph storage.
// Its contents are borrowed only for immediate command encoding.
type OwnSlotScratch struct{ glyphs []glyphItem }

func (p *OwnPainter) slotRun(n *Node, text string, raw []byte, scratch *OwnSlotScratch) (glyphRun, error) {
	if p.pooled == nil {
		return glyphRun{}, fmt.Errorf("pooled shaping required")
	}
	k := fontKeyFor(n.Style)
	// Stable, repeated short strings may use the existing bounded cache, but
	// arbitrary cold row data never populates it or retains transient text.
	if raw == nil && (text == "Open" || text == "Done") {
		return p.pooled.shape(p.a, k, text)
	}
	run, e := p.pooled.shapeBorrowed(p.a, k, text, raw, scratch.glyphs)
	if e == nil {
		scratch.glyphs = run.glyphs[:0]
	}
	return run, e
}

// EmitSlot converts typed text and a prelaid leaf to reusable draw commands.
// raw is an optional transient UTF-8 view, never retained. Cursor position is
// expressed in runes as in the existing scene API; negative means hidden.
func (p *OwnPainter) EmitSlot(out []ownraster.Command, n *Node, text string, raw []byte, caret int, scratch *OwnSlotScratch) ([]ownraster.Command, error) {
	if e := p.syncFontEpoch(); e != nil {
		return out, e
	}
	if raw != nil && caret >= 0 {
		return nil, fmt.Errorf("raw text does not support caret")
	}
	s, b := n.Style, ownRect(n.Bounds)
	run, e := p.slotRun(n, text, raw, scratch)
	if e != nil {
		return nil, e
	}
	if caret >= 0 && n.Kind == "input" {
		width := p.a.glyphCaretX(fontKeyFor(s), text, run, caret)
		if b.H > 18 && b.W > 3 {
			cx := min(b.X+b.W-3, b.X+s.PX+width+1)
			out = append(out, ownraster.Command{Box: ownraster.Rect{X: cx, Y: b.Y + 9, W: 1.5, H: b.H - 18}, Color: uint32(namedColor("indigo-300")), Volatile: true})
		}
	}
	x := b.X + s.PX
	if n.IsButton() {
		x = b.X + (b.W-run.width)/2
	}
	base := b.Y + b.H/2 + run.baselineOffset
	clip := textPixelClip(b)
	k := fontKeyFor(s)
	for _, g := range run.glyphs {
		key, gx, gy := glyphPosition(k, g, x, base)
		m, e := p.glyph(key)
		if e != nil {
			return nil, e
		}
		if m.mask != nil {
			out = append(out, ownraster.Command{Glyph: true, GlyphPPEM: k.size, Mask: m.mask, X: gx + m.left, Y: gy + m.top, Color: uint32(s.FG), Clip: clip})
		}
	}
	return out, nil
}
