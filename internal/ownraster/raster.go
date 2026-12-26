// Package ownraster is a CPU painter independent of window, font and painting libraries.
package ownraster

import (
	"image"
	"math"
	"sync"
	"unsafe"
)

// Rect describes fractional device-space bounds.
type Rect struct{ X, Y, W, H float64 }

// Surface owns an opaque ARGB pixel buffer.
type Surface struct {
	W, H   int
	Pixels []uint32
}

// New allocates a surface with the requested physical dimensions.
func New(w, h int) *Surface { return &Surface{w, h, make([]uint32, w*h)} }

// Reset resizes the reusable backing storage.
func (s *Surface) Reset(w, h int) {
	if cap(s.Pixels) < w*h {
		s.Pixels = make([]uint32, w*h)
	} else {
		s.Pixels = s.Pixels[:w*h]
	}
	s.W, s.H = w, h
}

// Image converts the opaque surface to a standard Go RGBA image.
func (s *Surface) Image() *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, s.W, s.H))
	for i, c := range s.Pixels {
		im.Pix[4*i] = byte(c >> 16)
		im.Pix[4*i+1] = byte(c >> 8)
		im.Pix[4*i+2] = byte(c)
		im.Pix[4*i+3] = byte(c >> 24)
	}
	return im
}

// Source-over blending onto an opaque pixel buffer. Rounded division is exact for 0..65025.
func div255(x uint32) uint32 { x += 128; return (x + (x >> 8)) >> 8 }
func blend(dst, src uint32, a uint8) uint32 {
	if a == 255 {
		return src | 0xff000000
	}
	if a == 0 {
		return dst
	}
	u := uint32(a)
	v := 255 - u
	// SWAR: process red and blue as two independent 16-bit lanes.
	const lanes uint32 = 0x00ff00ff
	rb := (src&lanes)*u + (dst&lanes)*v + 0x00800080
	rb += (rb >> 8) & lanes
	g := div255(((src>>8)&255)*u + ((dst>>8)&255)*v)
	return 0xff000000 | ((rb >> 8) & lanes) | g<<8
}
func fillSpan(p []uint32, c uint32) {
	if len(p) == 0 {
		return
	}
	c |= 0xff000000
	// Small spans use a simple loop; long ones use Go's vectorized memmove.
	if len(p) < 32 {
		for i := range p {
			p[i] = c
		}
		return
	}
	p[0] = c
	for n := 1; n < len(p); {
		n += copy(p[n:], p[:n])
	}
}

// Clear fills the entire surface with an opaque RGB color.
func (s *Surface) Clear(c uint32) { fillSpan(s.Pixels, c) }
func (s *Surface) span(y, l, r int, c uint32) {
	if y < 0 || y >= s.H {
		return
	}
	l = max(0, l)
	r = min(s.W, r)
	if r <= l {
		return
	}
	fillSpan(s.Pixels[y*s.W+l:y*s.W+r], c)
}
func (s *Surface) pixel(x, y int, c uint32, a uint8) {
	if x >= 0 && x < s.W && y >= 0 && y < s.H {
		i := y*s.W + x
		s.Pixels[i] = blend(s.Pixels[i], c, a)
	}
}
func integer(v float64) bool   { return v == math.Trunc(v) }
func coverage(v float64) uint8 { return uint8(math.Round(255 * max(0, min(1, v)))) }

// Fill draws an antialiased rectangle, clipped to the surface.
func (s *Surface) Fill(b Rect, c uint32) {
	if b.W <= 0 || b.H <= 0 {
		return
	}
	l, t, r, bt := b.X, b.Y, b.X+b.W, b.Y+b.H
	if integer(l) && integer(t) && integer(r) && integer(bt) {
		for y := max(0, int(t)); y < min(s.H, int(bt)); y++ {
			s.span(y, int(l), int(r), c)
		}
		return
	}
	// Fractional pixel area: solid interior remains a span.
	for y := max(0, int(math.Floor(t))); y < min(s.H, int(math.Ceil(bt))); y++ {
		cy := max(0, min(float64(y+1), bt)-max(float64(y), t))
		lo, hi := max(0, int(math.Floor(l))), min(s.W, int(math.Ceil(r)))
		if lo >= hi {
			continue
		}
		if cy == 1 {
			il, ir := max(lo, int(math.Ceil(l))), min(hi, int(math.Floor(r)))
			if ir > il {
				s.span(y, il, ir, c)
			}
			for x := lo; x < min(hi, il); x++ {
				s.pixel(x, y, c, coverage(min(float64(x+1), r)-max(float64(x), l)))
			}
			for x := max(lo, ir, il); x < hi; x++ {
				s.pixel(x, y, c, coverage(min(float64(x+1), r)-max(float64(x), l)))
			}
		} else {
			for x := lo; x < hi; x++ {
				s.pixel(x, y, c, coverage(cy*(min(float64(x+1), r)-max(float64(x), l))))
			}
		}
	}
}

// CornerCache shares immutable corner masks across render workers.
type CornerCache struct{ masks sync.Map }

func (c *CornerCache) corner(r int) []uint8 {
	if found, ok := c.masks.Load(r); ok {
		return found.([]uint8)
	}
	a := make([]uint8, r*r)
	const samples = 8
	for y := 0; y < r; y++ {
		for x := 0; x < r; x++ {
			n := 0
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					dx := float64(x) + (float64(sx)+.5)/samples - float64(r)
					dy := float64(y) + (float64(sy)+.5)/samples - float64(r)
					if dx*dx+dy*dy <= float64(r*r) {
						n++
					}
				}
			}
			a[y*r+x] = uint8((255*n + 32) / 64)
		}
	}
	exact, _ := c.masks.LoadOrStore(r, a)
	return exact.([]uint8)
}

// Round draws a rounded rectangle with cached antialiased corners.
func (s *Surface) Round(b Rect, r float64, c uint32, cache *CornerCache) {
	r = max(0, min(r, b.W/2, b.H/2))
	if r < .5 {
		s.Fill(b, c)
		return
	}
	if integer(r) && integer(b.X) && integer(b.Y) && integer(b.W) && integer(b.H) {
		rr, x, y, w, h := int(r), int(b.X), int(b.Y), int(b.W), int(b.H)
		m := cache.corner(rr)
		for j := max(0, -y); j < min(h, s.H-y); j++ {
			cy := min(j, h-1-j)
			if cy >= rr {
				s.span(y+j, x, x+w, c)
				continue
			}
			s.span(y+j, x+rr, x+w-rr, c)
			for i := 0; i < rr; i++ {
				a := m[cy*rr+i]
				s.pixel(x+i, y+j, c, a)
				s.pixel(x+w-1-i, y+j, c, a)
			}
		}
		return
	}
	// Fractional rounded bounds: exact sample positions, fast opaque interior.
	x0, y0, x1, y1 := b.X, b.Y, b.X+b.W, b.Y+b.H
	for y := max(0, int(math.Floor(y0))); y < min(s.H, int(math.Ceil(y1))); y++ {
		il, ir := max(0, int(math.Ceil(x0+r))), min(s.W, int(math.Floor(x1-r)))
		if float64(y) >= y0 && float64(y+1) <= y1 && ir > il {
			s.span(y, il, ir, c)
		} else {
			il, ir = 0, 0
		}
		for x := max(0, int(math.Floor(x0))); x < min(s.W, int(math.Ceil(x1))); x++ {
			if x >= il && x < ir {
				continue
			}
			if float64(x) >= x0 && float64(x+1) <= x1 && float64(y) >= y0+r && float64(y+1) <= y1-r {
				s.pixel(x, y, c, 255)
				continue
			}
			n := 0
			for sy := 0; sy < 8; sy++ {
				for sx := 0; sx < 8; sx++ {
					xx, yy := float64(x)+(float64(sx)+.5)/8, float64(y)+(float64(sy)+.5)/8
					if xx < x0 || xx >= x1 || yy < y0 || yy >= y1 {
						continue
					}
					dx := xx - max(x0+r, min(x1-r, xx))
					dy := yy - max(y0+r, min(y1-r, yy))
					if dx*dx+dy*dy <= r*r {
						n++
					}
				}
			}
			s.pixel(x, y, c, uint8((255*n+32)/64))
		}
	}
}

type maskSpan struct{ y, lo, hi int }

// Mask contains immutable coverage samples and compiled sparse spans.
type Mask struct {
	W, H  int
	Alpha []uint8
	spans []maskSpan
	color []uint32
}

// NewMask compiles sparse coverage strips once. This eliminates traversal of
// transparent glyph padding/holes on every draw.
func NewMask(w, h int, a []uint8) *Mask {
	if w < 0 || h < 0 || len(a) != w*h {
		panic("invalid mask")
	}
	m := &Mask{W: w, H: h, Alpha: a}
	for y := 0; y < h; y++ {
		for x := 0; x < w; {
			for x < w && a[y*w+x] == 0 {
				x++
			}
			lo := x
			for x < w && a[y*w+x] != 0 {
				x++
			}
			if lo < x {
				m.spans = append(m.spans, maskSpan{y, lo, x})
			}
		}
	}
	return m
}

// StorageBytes returns the memory reserved by an immutable CPU mask and its
// acceleration spans, excluding the allocator's own metadata.
func (m *Mask) StorageBytes() int {
	if m == nil {
		return 0
	}
	return int(unsafe.Sizeof(*m)) + cap(m.Alpha) + cap(m.color)*4 + cap(m.spans)*int(unsafe.Sizeof(maskSpan{}))
}

// PaintMask blends coverage into the clipped destination.
func (s *Surface) PaintMask(x, y int, m *Mask, c uint32, clip image.Rectangle) {
	if m == nil {
		return
	}
	r := image.Rect(x, y, x+m.W, y+m.H).Intersect(clip).Intersect(image.Rect(0, 0, s.W, s.H))
	for _, span := range m.spans {
		j := y + span.y
		if j < r.Min.Y || j >= r.Max.Y {
			continue
		}
		lo, hi := max(r.Min.X, x+span.lo), min(r.Max.X, x+span.hi)
		if lo >= hi {
			continue
		}
		dst := s.Pixels[j*s.W+lo : j*s.W+hi]
		src := m.Alpha[span.y*m.W+lo-x : span.y*m.W+hi-x]
		for i, a := range src {
			dst[i] = blend(dst[i], c, a)
		}
	}
}

// Command describes a fill or a cached coverage-mask operation.
type Command struct {
	Box       Rect
	Radius    float64
	Color     uint32
	Mask      *Mask
	X, Y      int
	Clip      image.Rectangle
	Volatile  bool
	Glyph     bool    // marks text coverage for PaintTypography; legacy Paint is unchanged
	GlyphPPEM float64 // physical pixels per em, for optional optical contrast
}

// Paint executes commands in order.
func (s *Surface) Paint(commands []Command, c *CornerCache) {
	for _, cmd := range commands {
		if cmd.Mask != nil {
			s.PaintMask(cmd.X, cmd.Y, cmd.Mask, cmd.Color, cmd.Clip)
		} else {
			s.Round(cmd.Box, cmd.Radius, cmd.Color, c)
		}
	}
}

// CopyRows copies only the visible portion of an opaque retained layer.
func (s *Surface) CopyRows(src *Surface, y int) {
	if s.W != src.W {
		panic("layer width differs")
	}
	start, end := max(0, -y), min(src.H, s.H-y)
	if start >= end {
		return
	}
	copy(s.Pixels[(y+start)*s.W:(y+end)*s.W], src.Pixels[start*src.W:end*src.W])
}
