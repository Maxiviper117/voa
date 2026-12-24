package ownraster

import (
	"image"
	"math"
)

// GlyphContrast is optional bounded edge-coverage compensation. It models an
// optical contrast adjustment, not a geometrically emboldened outline.
// Zero preserves original FreeType coverage. Positive values increase
// partial coverage, negative values reduce it (range -255..255).
type GlyphContrast int16

// GlyphLUT returns the exact tables shared by CPU and GPU color-correct text.
// Decode maps an sRGB code to Q0.16 linear light, encode maps linear light
// to nearest sRGB code. The tables' quantization error is bounded by one
// output code versus an analytic double-precision reference.
func GlyphLUT() ([256]uint16, [65536]uint8) {
	return glyphDecode, glyphEncode
}

var glyphDecode, glyphEncode = makeGlyphLUT()

func makeGlyphLUT() ([256]uint16, [65536]uint8) {
	var decode [256]uint16
	var encode [65536]uint8
	for i := range decode {
		x := float64(i) / 255
		if x <= .04045 {
			x /= 12.92
		} else {
			x = math.Pow((x+.055)/1.055, 2.4)
		}
		decode[i] = uint16(math.Round(x * 65535))
	}
	for i := range encode {
		x := float64(i) / 65535
		if x <= .0031308 {
			x *= 12.92
		} else {
			x = 1.055*math.Pow(x, 1/2.4) - .055
		}
		encode[i] = uint8(math.Round(x * 255))
	}
	return decode, encode
}

func linearGlyphChannel(dst, src, a uint8) uint8 {
	if a == 0 {
		return dst
	}
	if a == 255 {
		return src
	}
	s, d := uint32(glyphDecode[src]), uint32(glyphDecode[dst])
	v := (s*uint32(a) + d*uint32(255-a) + 127) / 255
	return glyphEncode[v]
}

// BlendGlyphRGB composites independent R/G/B coverage over an opaque sRGB
// destination in linear light. Equal coverages perform grayscale AA. It is
// valid for device-matched LCD masks only on an opaque final pixel surface;
// never encode LCD coverage as an ordinary single-alpha image.
func BlendGlyphRGB(dst, src uint32, r, g, b uint8) uint32 {
	if r == 0 && g == 0 && b == 0 {
		return dst
	}
	if r == 255 && g == 255 && b == 255 {
		return src | 0xff000000
	}
	return 0xff000000 | uint32(linearGlyphChannel(uint8(dst>>16), uint8(src>>16), r))<<16 |
		uint32(linearGlyphChannel(uint8(dst>>8), uint8(src>>8), g))<<8 |
		uint32(linearGlyphChannel(uint8(dst), uint8(src), b))
}

// GlyphAdjustedCoverage applies a monotone endpoint-preserving contrast
// correction. It leaves unpainted and fully covered pixels untouched.
func GlyphAdjustedCoverage(a uint8, contrast GlyphContrast) uint8 {
	u := int32(a)
	v := int32(max(-255, min(255, contrast))) * u * (255 - u)
	if v < 0 {
		v = -((-v + 32512) / 65025)
	} else {
		v = (v + 32512) / 65025
	}
	return uint8(max(0, min(255, u+v)))
}

type glyphPalette struct {
	src, bg  uint32
	contrast GlyphContrast
	valid    bool
	pixels   [256]uint32
}

// GlyphBlender caches a bounded set of foreground/background transfer tables.
// It is owned by a single painter or worker. For nonuniform backgrounds the
// exact channel computation reads the actual destination, never a guessed one.
type GlyphBlender struct {
	palettes [32]glyphPalette
	Contrast GlyphContrast
	// Adaptive enables an experimental size/background-polarity contrast
	// adjustment for glyph commands with known physical ppem.
	Adaptive bool
}

func (b *GlyphBlender) palette(src, bg uint32) *glyphPalette {
	return b.paletteFor(src, bg, b.Contrast)
}

func (b *GlyphBlender) paletteFor(src, bg uint32, contrast GlyphContrast) *glyphPalette {
	src |= 0xff000000
	bg |= 0xff000000
	idx := (src*0x9e3779b1 ^ bg*0x85ebca77 ^ uint32(contrast)*0xc2b2ae35) >> 27
	p := &b.palettes[idx]
	if !p.valid || p.src != src || p.bg != bg || p.contrast != contrast {
		p.src, p.bg, p.contrast, p.valid = src, bg, contrast, true
		for i := range p.pixels {
			a := GlyphAdjustedCoverage(uint8(i), contrast)
			p.pixels[i] = BlendGlyphRGB(bg, src, a, a, a)
		}
	}
	return p
}

// AdaptiveGlyphContrast chooses an optional experimental contrast curve from
// nominal foreground/background lightness and physical pixels per em. It does
// not change glyph advances or invent an optical font axis. This tapers off
// at larger sizes where more pixels are fully covered.
func AdaptiveGlyphContrast(src, bg uint32, ppem float64) GlyphContrast {
	if math.IsNaN(ppem) || math.IsInf(ppem, 0) || ppem <= 0 || ppem >= 20 {
		return 0
	}
	luma := func(c uint32) float64 {
		r, g, b := float64(glyphDecode[uint8(c>>16)]), float64(glyphDecode[uint8(c>>8)]), float64(glyphDecode[uint8(c)])
		return (r*.2126 + g*.7152 + b*.0722) / 65535
	}
	delta := luma(bg) - luma(src)
	strength := min(1., max(0., (20-ppem)/10)) * min(1., math.Abs(delta)*1.4)
	if delta > 0 {
		return GlyphContrast(math.Round(112 * strength))
	}
	return GlyphContrast(-math.Round(44 * strength))
}

// PaintGlyphMask draws linear-light text coverage with an optional cached
// palette. Contrast is applied only to partial glyph coverage, not other UI
// shapes. All clipping and coverage spans honor the existing mask contract.
func (s *Surface) PaintGlyphMask(x, y int, m *Mask, c uint32, clip image.Rectangle, b *GlyphBlender) {
	s.PaintGlyphMaskAtSize(x, y, m, c, clip, b, 0)
}

// PaintGlyphMaskAtSize allows an explicit optical contrast profile in device
// pixels. The actual background is always read for the linear blend.
func (s *Surface) PaintGlyphMaskAtSize(x, y int, m *Mask, c uint32, clip image.Rectangle, b *GlyphBlender, ppem float64) {
	if m == nil {
		return
	}
	r := image.Rect(x, y, x+m.W, y+m.H).Intersect(clip).Intersect(image.Rect(0, 0, s.W, s.H))
	if r.Empty() {
		return
	}
	var p *glyphPalette
	contrast := GlyphContrast(0)
	if b != nil {
		contrast = b.Contrast
		bg := s.Pixels[r.Min.Y*s.W+r.Min.X]
		if b.Adaptive {
			contrast = GlyphContrast(max(-255, min(255, int(contrast)+int(AdaptiveGlyphContrast(c, bg, ppem)))))
		}
		// On flat backgrounds the first visible source pixel is a useful
		// candidate. At every pixel verify the destination actually matches.
		p = b.paletteFor(c, bg, contrast)
	}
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
		coverage := m.Alpha[span.y*m.W+lo-x : span.y*m.W+hi-x]
		if p != nil {
			for i, a := range coverage {
				if dst[i] == p.bg {
					dst[i] = p.pixels[a]
				} else {
					v := GlyphAdjustedCoverage(a, contrast)
					dst[i] = BlendGlyphRGB(dst[i], c, v, v, v)
				}
			}
		} else {
			for i, a := range coverage {
				dst[i] = BlendGlyphRGB(dst[i], c, a, a, a)
			}
		}
	}
}

// PaintTypography executes the same painter-ordered commands as Paint, using
// linear-light compositing only for marked glyph masks. Other vector paint
// remains unchanged. Supply a persistent GlyphBlender for reused text palettes.
func (s *Surface) PaintTypography(commands []Command, c *CornerCache, b *GlyphBlender) {
	for _, cmd := range commands {
		switch {
		case cmd.Mask != nil && cmd.Glyph:
			s.PaintGlyphMaskAtSize(cmd.X, cmd.Y, cmd.Mask, cmd.Color, cmd.Clip, b, cmd.GlyphPPEM)
		case cmd.Mask != nil:
			s.PaintMask(cmd.X, cmd.Y, cmd.Mask, cmd.Color, cmd.Clip)
		default:
			s.Round(cmd.Box, cmd.Radius, cmd.Color, c)
		}
	}
}
