// Package layout computes renderer-neutral measurements and bounds.
package layout

import (
	"github.com/Maxiviper117/voa/style"
	"math"
)

// Rect specifies the origin and size available to a layout pass.
type Rect struct{ X, Y, W, H float64 }

// Access adapts a retained tree without making layout depend on its owner.
type Access[N any] struct {
	Style          func(N) style.Style
	Kind           func(N) string
	Label          func(N) string
	MeasuredWidth  func(N) float64
	MeasuredHeight func(N) float64
	Children       func(N) []N
	Absolute       func(N) *Rect
	SetBounds      func(N, Rect)
	ScrollY        func(N) (float64, bool)
}

func (a Access[N]) Preferred(n N) (w, h float64) {
	s := a.Style(n)
	if a.Kind(n) != "box" {
		w = float64(len([]rune(a.Label(n))))*s.Size*.61 + 2*s.PX
		if a.MeasuredWidth(n) > 0 {
			w = a.MeasuredWidth(n) + 2*s.PX
		}
		h = s.Size*1.35 + 2*s.PY
		if a.MeasuredHeight != nil {
			h = math.Max(h, a.MeasuredHeight(n)+2*s.PY)
		}
	} else {
		for i, c := range a.Children(n) {
			if i > 0 && a.ScrollY != nil {
				if _, ok := a.ScrollY(n); ok {
					break
				}
			}
			cw, ch := a.Preferred(c)
			if s.Stack {
				w = math.Max(w, cw)
				h = math.Max(h, ch)
			} else if s.Row {
				w += cw
				if i > 0 {
					w += s.Gap
				}
				h = math.Max(h, ch)
			} else {
				h += ch
				if i > 0 {
					h += s.Gap
				}
				w = math.Max(w, cw)
			}
		}
		w += 2 * s.PX
		h += 2 * s.PY
	}
	if s.W > 0 {
		w = s.W
	}
	if s.H > 0 {
		h = s.H
	}
	return
}
func (a Access[N]) Layout(n N, rect Rect) {
	if absolute := a.Absolute(n); absolute != nil {
		rect = *absolute
	}
	a.SetBounds(n, rect)
	s := a.Style(n)
	if len(a.Children(n)) == 0 {
		return
	}
	if a.ScrollY != nil {
		if offset, ok := a.ScrollY(n); ok && len(a.Children(n)) >= 1 {
			child := a.Children(n)[0]
			_, natural := a.Preferred(child)
			w, h := math.Max(0, rect.W-2*s.PX), math.Max(0, rect.H-2*s.PY)
			content := math.Max(h, natural)
			offset = math.Max(0, math.Min(offset, content-h))
			x, y := rect.X+s.PX, rect.Y+s.PY
			if len(a.Children(n)) > 1 {
				thumb := a.Children(n)[1]
				barW := min(w, a.Style(thumb).W)
				if content > h && h > 0 && barW > 0 {
					thumbH := min(h, max(3*barW, h*h/content))
					thumbY := y + (h-thumbH)*offset/(content-h)
					a.Layout(thumb, Rect{x + w - barW, thumbY, barW, thumbH})
					w = max(0, w-2*barW)
				} else {
					a.Layout(thumb, Rect{x + w, y, 0, 0})
				}
			}
			a.Layout(child, Rect{x, y - offset, w, content})
			return
		}
	}
	if s.Stack {
		for _, c := range a.Children(n) {
			a.Layout(c, rect)
		}
		return
	}
	x, y := rect.X+s.PX, rect.Y+s.PY
	w, h := math.Max(0, rect.W-2*s.PX), math.Max(0, rect.H-2*s.PY)
	main, cross := h, w
	if s.Row {
		main, cross = w, h
	}
	sizes := make([]float64, len(a.Children(n)))
	crossSizes := make([]float64, len(a.Children(n)))
	total := s.Gap * float64(len(sizes)-1)
	grow := 0
	for i, c := range a.Children(n) {
		cw, ch := a.Preferred(c)
		if s.Row {
			sizes[i], crossSizes[i] = cw, ch
		} else {
			sizes[i], crossSizes[i] = ch, cw
		}
		if a.Style(c).Grow {
			sizes[i] = 0
			grow++
		}
		total += sizes[i]
	}
	spare := math.Max(0, main-total)
	gap := s.Gap
	pos := 0.0
	if grow == 0 {
		switch s.Justify {
		case "justify-center":
			pos = spare / 2
		case "justify-end":
			pos = spare
		case "justify-between":
			if len(sizes) > 1 {
				gap += spare / float64(len(sizes)-1)
			}
		}
	}
	for i, c := range a.Children(n) {
		m, cr := sizes[i], cross
		if a.Style(c).Grow {
			m = spare / float64(grow)
		}
		explicitCross := a.Style(c).W
		if s.Row {
			explicitCross = a.Style(c).H
		}
		if explicitCross > 0 {
			cr = math.Min(cross, explicitCross)
		} else if s.Center {
			cr = math.Min(cross, crossSizes[i])
		}
		offset := 0.0
		if s.Center {
			offset = (cross - cr) / 2
		}
		if s.Row {
			a.Layout(c, Rect{x + pos, y + offset, m, cr})
		} else {
			a.Layout(c, Rect{x + offset, y + pos, cr, m})
		}
		pos += m + gap
	}
}
