package ownraster

import (
	"fmt"
	"image"
	"math"
	"slices"
)

// NewColorGlyph owns a copy of tightly packed, premultiplied sRGB ARGB pixels.
// Coverage spans are derived from alpha; intrinsic RGB is never tinted.
func NewColorGlyph(w, h int, pixels []uint32) (*Mask, error) {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 8<<20 || len(pixels) != w*h {
		return nil, fmt.Errorf("invalid color glyph dimensions")
	}
	a := make([]byte, len(pixels))
	for i, p := range pixels {
		v := byte(p >> 24)
		if byte(p>>16) > v || byte(p>>8) > v || byte(p) > v {
			return nil, fmt.Errorf("non-premultiplied color glyph")
		}
		a[i] = v
	}
	m := NewMask(w, h, a)
	m.color = slices.Clone(pixels)
	return m, nil
}

// IsColor reports whether this mask stores native premultiplied color.
func (m *Mask) IsColor() bool { return m != nil && m.color != nil }

func colorOver(dst, src uint32, opacity uint8) uint32 {
	a := div255((src >> 24) * uint32(opacity))
	if a == 0 {
		return dst
	}
	if a == 255 {
		return src
	}
	var out uint32 = 0xff000000
	for _, shift := range []uint{0, 8, 16} {
		v := div255(((src>>shift)&255)*uint32(opacity)) + div255(((dst>>shift)&255)*(255-a))
		out |= min(v, 255) << shift
	}
	return out
}

// paintColor handles actual native color pixels before the alpha coverage
// paths; transformed samples are reconstructed in premultiplied space.
func (c *RetainedCanvas) paintColor(p MaskPaint, clip image.Rectangle) {
	m := p.Mask
	dx, dy := p.P1.X-p.P0.X, p.P1.Y-p.P0.Y
	ex, ey := p.P3.X-p.P0.X, p.P3.Y-p.P0.Y
	translation := dy == 0 && ex == 0 && math.Abs(dx-p.Src.W) < 1e-5 && math.Abs(ey-p.Src.H) < 1e-5 &&
		integer(p.Src.X) && integer(p.Src.Y) && integer(p.Src.W) && integer(p.Src.H)
	if translation && dx == p.Src.W && ey == p.Src.H && integer(p.P0.X) && integer(p.P0.Y) {
		x, y := int(p.P0.X-p.Src.X), int(p.P0.Y-p.Src.Y)
		clip = clip.Intersect(image.Rect(int(p.P0.X), int(p.P0.Y), int(p.P1.X), int(p.P3.Y)))
		for yy := clip.Min.Y; yy < clip.Max.Y; yy++ {
			for xx := clip.Min.X; xx < clip.Max.X; xx++ {
				i := yy*c.Surface.W + xx
				c.Surface.Pixels[i] = colorOver(c.Surface.Pixels[i], m.color[(yy-y)*m.W+xx-x], p.Opacity)
			}
		}
		return
	}
	det := dx*ey - dy*ex
	if math.Abs(det) < 1e-12 {
		return
	}
	// Transparent crop padding, including premultiplied RGB. For a 1:1
	// translation, one bilinear sample exactly integrates shifted pixels.
	at := func(x, y int) uint32 {
		if x < 0 || y < 0 || x >= m.W || y >= m.H || float64(x+1) <= p.Src.X || float64(y+1) <= p.Src.Y ||
			float64(x) >= p.Src.X+p.Src.W || float64(y) >= p.Src.Y+p.Src.H {
			return 0
		}
		return m.color[y*m.W+x]
	}
	sample := func(px, py float64, sums *[4]float64, weight float64) {
		x, y := px-p.P0.X, py-p.P0.Y
		u, v := (x*ey-y*ex)/det, (y*dx-x*dy)/det
		if !translation && (u < 0 || u >= 1 || v < 0 || v >= 1) {
			return
		}
		sx, sy := p.Src.X+u*p.Src.W-.5, p.Src.Y+v*p.Src.H-.5
		ix, iy := int(math.Floor(sx)), int(math.Floor(sy))
		fx, fy := sx-float64(ix), sy-float64(iy)
		pixels := [4]uint32{at(ix, iy), at(ix+1, iy), at(ix, iy+1), at(ix+1, iy+1)}
		weights := [4]float64{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy}
		for j, v := range pixels {
			for k := 0; k < 4; k++ {
				sums[k] += float64(byte(v>>uint(8*k))) * weights[j] * weight
			}
		}
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			var sums [4]float64
			if translation {
				sample(float64(x)+.5, float64(y)+.5, &sums, 1)
			} else {
				for _, oy := range []float64{.25, .75} {
					for _, ox := range []float64{.25, .75} {
						sample(float64(x)+ox, float64(y)+oy, &sums, .25)
					}
				}
			}
			var src uint32
			for k, v := range sums {
				src |= uint32(math.Round(max(0, min(v, 255)))) << uint(8*k)
			}
			i := y*c.Surface.W + x
			c.Surface.Pixels[i] = colorOver(c.Surface.Pixels[i], src, p.Opacity)
		}
	}
}
