package rendergeo

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

// Shape is a renderer-neutral primitive emitted from an already arranged
// scene node. Width zero is a fill; positive width is a bordered shape.
type Shape struct {
	Bounds             scene.Rect
	Radius, Width      float64
	Stroke, Background style.Color
}

// BaseShapes emits the exact paint order of the production scene node:
// focus ring, then shared border/interior or plain background.
func BaseShapes(dst []Shape, b scene.Rect, s style.Style) []Shape {
	if rw := s.RingWidth; rw > 0 {
		dst = append(dst, Shape{Bounds: scene.Rect{X: b.X - rw, Y: b.Y - rw, W: b.W + 2*rw, H: b.H + 2*rw}, Radius: s.Radius + rw, Width: rw, Stroke: s.RingColor})
	}
	if s.Border {
		bw := s.BorderWidth
		if bw <= 0 {
			bw = 1
		}
		dst = append(dst, Shape{Bounds: b, Radius: s.Radius, Width: bw, Stroke: s.Stroke, Background: s.BG})
	} else if s.BG != 0 {
		dst = append(dst, Shape{Bounds: b, Radius: s.Radius, Stroke: s.BG})
	}
	return dst
}

// EditorShapes emits selection, preedit underline and caret over the node's
// background. CaretX is supplied by the active native font provider, in
// physical pixels relative to the text origin. Indices are scene rune offsets.
func EditorShapes(dst []Shape, b scene.Rect, s style.Style, display scene.TextPresentation, scale float64, caretX func(int) float64) []Shape {
	if caretX == nil {
		return dst
	}
	f := scale
	xAt := func(i int) float64 { return max(b.X, min(b.X+b.W-3*f, b.X+s.PX+caretX(i))) }
	selectionColor, _ := style.NamedColor("indigo-200")
	preeditColor, _ := style.NamedColor("indigo-600")
	caretColor, _ := style.NamedColor("indigo-300")
	if display.SelectionStart < display.SelectionEnd {
		x1, x2 := xAt(display.SelectionStart), xAt(display.SelectionEnd)
		dst = append(dst, Shape{Bounds: scene.Rect{X: min(x1, x2), Y: b.Y + 5*f, W: max(0, max(x1, x2)-min(x1, x2)), H: max(0, b.H-10*f)}, Stroke: selectionColor})
	}
	if display.PreeditStart < display.PreeditEnd {
		x1, x2 := xAt(display.PreeditStart), xAt(display.PreeditEnd)
		dst = append(dst, Shape{Bounds: scene.Rect{X: min(x1, x2), Y: b.Y + b.H - 5*f, W: max(0, max(x1, x2)-min(x1, x2)), H: f}, Stroke: preeditColor})
	}
	if display.Caret >= 0 {
		cx := xAt(display.Caret) + f
		dst = append(dst, Shape{Bounds: scene.Rect{X: min(b.X+b.W-3*f, cx), Y: b.Y + 9*f, W: 1.5 * f, H: max(0, b.H-18*f)}, Stroke: caretColor})
	}
	return dst
}
