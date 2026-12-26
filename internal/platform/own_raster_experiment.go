//go:build !android && (linux || (windows && amd64))

package platform

/*
#include "native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"image"
	"math"
	"time"
	"unsafe"
)

type ownGlyph struct {
	mask      *ownraster.Mask
	left, top int
}

// OwnPainter shares Voa's existing font shaping and glyph rasterization, but all
// painting and compositing after receiving coverage masks is implemented in Go.
type OwnPainter struct {
	fontEpoch uint64
	a         *AtlasRenderer
	glyphs    map[atlasKey]ownGlyph
	Corners   ownraster.CornerCache
	pooled    *ownShapePool
}

// NewOwnPainter creates a custom painter backed by the existing font service.
func NewOwnPainter(a *AtlasRenderer) *OwnPainter {
	var epoch uint64
	if a != nil {
		epoch = a.fontEpoch
	}
	return &OwnPainter{a: a, fontEpoch: epoch, glyphs: map[atlasKey]ownGlyph{}}
}

// EnablePooledShaping reuses font sessions, HarfBuzz buffers and bounded shaped runs.
func (p *OwnPainter) EnablePooledShaping() {
	if p.pooled == nil {
		p.pooled = newOwnShapePool()
	}
}

// Close frees pooled font resources before the AtlasRenderer is closed.
func (p *OwnPainter) Close() {
	if p.pooled != nil {
		p.pooled.close()
		p.pooled = nil
	}
}
func (p *OwnPainter) syncFontEpoch() error {
	if p == nil || p.a == nil || p.a.fontEpoch == 0 {
		return fmt.Errorf("font service is closed")
	}
	if p.fontEpoch != p.a.fontEpoch {
		// Face IDs and pooled HarfBuzz sessions belong to a font-service
		// generation. A native drawable rebuild can recycle numeric IDs.
		clear(p.glyphs)
		if p.pooled != nil {
			p.pooled.close()
			p.pooled = newOwnShapePool()
		}
		p.fontEpoch = p.a.fontEpoch
	}
	return nil
}
func (p *OwnPainter) shape(k fontKey, text string) (glyphRun, error) {
	if e := p.syncFontEpoch(); e != nil {
		return glyphRun{}, e
	}
	if p.pooled != nil {
		return p.pooled.shape(p.a, k, text)
	}
	return p.a.shape(k, text)
}
func (p *OwnPainter) measure(n *Node) error {
	if e := p.syncFontEpoch(); e != nil {
		return e
	}
	if p.pooled == nil {
		return p.a.measure(n)
	}
	if label := n.DisplayLabel(); n.Kind != "box" && n.Kind != "icon" && label != "" {
		run, e := p.shape(fontKeyFor(n.Style), label)
		if e != nil {
			return e
		}
		n.MeasuredWidth = math.Ceil(run.width) + 3
		n.MeasuredHeight = math.Ceil(run.height)
	}
	for _, c := range n.Children {
		if e := p.measure(c); e != nil {
			return e
		}
	}
	return nil
}
func (p *OwnPainter) glyph(k atlasKey) (ownGlyph, error) {
	if e := p.syncFontEpoch(); e != nil {
		return ownGlyph{}, e
	}
	if m, ok := p.glyphs[k]; ok {
		return m, nil
	}
	if k.kind != "glyph" {
		return ownGlyph{}, fmt.Errorf("icon path compiler not implemented")
	}
	m := C.raster_glyph_phase(p.a.fontForGlyph(fontKey{size: float64(k.size), bold: k.bold, mono: k.mono}, k.face), C.ulong(k.glyph), C.int(k.phase))
	g := ownGlyph{left: int(m.left), top: int(m.top)}
	if m.w > 0 && m.h > 0 {
		if m.pixels == nil {
			return g, fmt.Errorf("glyph mask allocation failed")
		}
		defer C.free(unsafe.Pointer(m.pixels))
		pixels := unsafe.Slice(m.pixels, int(m.w*m.h))
		alpha := make([]uint8, len(pixels))
		for i, v := range pixels {
			alpha[i] = uint8(v >> 24)
		}
		g.mask = ownraster.NewMask(int(m.w), int(m.h), alpha)
	}
	// Old commands retain their masks independently. Discarding the map
	// cannot invalidate any outstanding immutable command.
	if len(p.glyphs) >= 4096 {
		clear(p.glyphs)
	}
	p.glyphs[k] = g
	return g, nil
}
func ownQuant(v float64) float64 { return math.Round(v*256) / 256 }
func ownRect(b Rect) Rect {
	return Rect{X: ownQuant(b.X), Y: ownQuant(b.Y), W: ownQuant(b.W), H: ownQuant(b.H)}
}

// Compile lays out a scene and builds renderer-independent fill and mask commands.
func (p *OwnPainter) Compile(root *Node, bounds Rect) ([]ownraster.Command, error) {
	if e := p.measure(root); e != nil {
		return nil, e
	}
	root.Layout(bounds)
	return p.CompileLaidOut(root, nil)
}

// CompileLaidOut encodes commands using already validated geometry and reusable storage.
func (p *OwnPainter) CompileLaidOut(root *Node, out []ownraster.Command) ([]ownraster.Command, error) {
	return p.compileCommands(root, out, false, false)
}

// CompileDynamic encodes only glyphs and caret after a matching static template was painted.
func (p *OwnPainter) CompileDynamic(root *Node, out []ownraster.Command) ([]ownraster.Command, error) {
	return p.compileCommands(root, out, true, false)
}
func (p *OwnPainter) compileCommands(root *Node, out []ownraster.Command, skipStatic, shapesOnly bool) ([]ownraster.Command, error) {
	out = out[:0]
	if cap(out) < 128 {
		out = make([]ownraster.Command, 0, 128)
	}
	appendFill := func(b Rect, r float64, c Color) {
		if b.W > 0 && b.H > 0 {
			out = append(out, ownraster.Command{Box: ownraster.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H}, Radius: r, Color: uint32(c)})
		}
	}
	var shapes func(*Node, Color) error
	shapes = func(n *Node, parent Color) error {
		b, s := ownRect(n.Bounds), n.Style
		bg := parent
		if s.BG != 0 {
			bg = s.BG
		}
		if !skipStatic {
			if s.RingWidth > 0 {
				rw := s.RingWidth
				appendFill(Rect{X: b.X - rw, Y: b.Y - rw, W: b.W + 2*rw, H: b.H + 2*rw}, s.Radius+rw, s.RingColor)
				if !s.Border && s.BG == 0 {
					appendFill(b, s.Radius, parent)
				}
			}
			if s.Border {
				appendFill(b, s.Radius, s.Stroke)
				bw := s.BorderWidth
				if bw <= 0 {
					bw = 1
				}
				appendFill(Rect{X: b.X + bw, Y: b.Y + bw, W: b.W - 2*bw, H: b.H - 2*bw}, max(0, s.Radius-bw), bg)
			} else if s.BG != 0 {
				appendFill(b, s.Radius, bg)
			}
		}
		if n.Kind == "input" && n.Caret >= 0 {
			display := n.TextPresentation()
			run, e := p.shape(fontKeyFor(s), display.Text)
			if e != nil {
				return e
			}
			caretX := func(i int) float64 {
				return max(b.X, min(b.X+b.W-3, b.X+s.PX+p.a.glyphCaretX(fontKeyFor(s), display.Text, run, i)))
			}
			if display.SelectionStart < display.SelectionEnd {
				x1, x2 := caretX(display.SelectionStart), caretX(display.SelectionEnd)
				appendFill(Rect{X: min(x1, x2), Y: b.Y + 5, W: max(0, max(x1, x2)-min(x1, x2)), H: max(0, b.H-10)}, 0, namedColor("indigo-200"))
			}
			if display.PreeditStart < display.PreeditEnd {
				x1, x2 := caretX(display.PreeditStart), caretX(display.PreeditEnd)
				appendFill(Rect{X: min(x1, x2), Y: b.Y + b.H - 5, W: max(0, max(x1, x2)-min(x1, x2)), H: 1}, 0, namedColor("indigo-600"))
			}
			if display.Caret >= 0 {
				cx := min(b.X+b.W-3, caretX(display.Caret)+1)
				appendFill(Rect{X: cx, Y: b.Y + 9, W: 1.5, H: max(0, b.H-18)}, 0, namedColor("indigo-300"))
				if b.H > 18 && len(out) > 0 {
					out[len(out)-1].Volatile = true
				}
			}
		}

		for _, c := range n.Children {
			if e := shapes(c, bg); e != nil {
				return e
			}
		}
		return nil
	}
	if e := shapes(root, 0x020617); e != nil {
		return nil, e
	}
	if shapesOnly {
		return out, nil
	}
	var contents func(*Node) error
	contents = func(n *Node) error {
		s, b := n.Style, ownRect(n.Bounds)
		if n.Kind == "icon" {
			return fmt.Errorf("custom icon paths not implemented")
		}
		if label := n.DisplayLabel(); n.Kind != "box" && label != "" {
			k := fontKeyFor(s)
			run, e := p.shape(k, label)
			if e != nil {
				return e
			}
			x := b.X + s.PX
			if n.IsButton() {
				x = b.X + (b.W-run.width)/2
			}
			base := b.Y + b.H/2 + run.baselineOffset
			clip := textPixelClip(b)
			for _, g := range run.glyphs {
				key, gx, gy := glyphPosition(k, g, x, base)
				m, e := p.glyph(key)
				if e != nil {
					return e
				}
				if m.mask != nil {
					out = append(out, ownraster.Command{Glyph: true, GlyphPPEM: k.size, Mask: m.mask, X: gx + m.left, Y: gy + m.top, Color: uint32(s.FG), Clip: clip})
				}
			}
		}
		for _, c := range n.Children {
			if e := contents(c); e != nil {
				return e
			}
		}
		return nil
	}
	if e := contents(root); e != nil {
		return nil, e
	}
	return out, nil
}

// OwnPresent uploads our final pixel buffer; SDL is a window/present transport,
// never a shape, text or geometry rasterizer in this path.
func (w *Window) OwnPresent(s *ownraster.Surface) error {
	if s.W != w.Width || s.H != w.Height {
		return fmt.Errorf("frame dimensions")
	}
	if w.cpuPresent != nil {
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			_, err := w.cpuPresent.submit(s, []image.Rectangle{image.Rect(0, 0, s.W, s.H)})
			if !errors.Is(err, errCPUDeferred) {
				return err
			}
			if err := PumpPresentationFixture(w); err != nil {
				return err
			}
			time.Sleep(time.Millisecond)
		}
		return fmt.Errorf("native CPU presentation timed out")
	}
	return w.ownPresentLegacy(s)
}
