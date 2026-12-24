package ownraster

import (
	"image"
	"math"
	"math/rand"
	"os"
	"slices"
	"testing"
)

func decodeRef(v uint8) float64 {
	x := float64(v) / 255
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}
func encodeRef(x float64) uint8 {
	if x <= .0031308 {
		x *= 12.92
	} else {
		x = 1.055*math.Pow(x, 1/2.4) - .055
	}
	return uint8(math.Round(x * 255))
}
func refGlyph(dst, src uint32, r, g, b uint8) uint32 {
	out := uint32(0xff000000)
	for i, a := range []uint8{b, g, r} {
		shift := uint(i * 8)
		c := float64(a) / 255
		d, s := decodeRef(uint8(dst>>shift)), decodeRef(uint8(src>>shift))
		out |= uint32(encodeRef(s*c+d*(1-c))) << shift
	}
	return out
}

func TestGlyphLinearCoverage(t *testing.T) {
	if got := BlendGlyphRGB(0xffffffff, 0, 128, 128, 128); got != 0xffbbbbbb {
		t.Fatalf("half-covered black on white: %#x", got)
	}
	if got := BlendGlyphRGB(0xff000000, 0xffffff, 128, 128, 128); got != 0xffbcbcbc {
		t.Fatalf("half-covered white on black: %#x", got)
	}
	rng := rand.New(rand.NewSource(84))
	maxErr := 0
	for range 300_000 {
		dst := 0xff000000 | uint32(rng.Intn(1<<24))
		src := uint32(rng.Intn(1 << 24))
		r, g, b := uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256))
		got, want := BlendGlyphRGB(dst, src, r, g, b), refGlyph(dst, src, r, g, b)
		for i := range 3 {
			delta := int(uint8(got>>uint(8*i))) - int(uint8(want>>uint(8*i)))
			if delta < 0 {
				delta = -delta
			}
			maxErr = max(maxErr, delta)
		}
	}
	if maxErr > 1 {
		t.Fatal("Q16 reference error", maxErr)
	}
	t.Logf("300,000 arbitrary RGB masks/destination/source pairs (900,000 channel samples), max %d output code vs analytic sRGB", maxErr)
	for k := -255; k <= 255; k++ {
		prev := uint8(0)
		for i := range 256 {
			a := GlyphAdjustedCoverage(uint8(i), GlyphContrast(k))
			if a < prev || (k >= 0 && a < uint8(i)) || (k <= 0 && a > uint8(i)) || (i == 0 && a != 0) || (i == 255 && a != 255) {
				t.Fatal("contrast not monotone or invalid endpoint", k, i, a)
			}
			prev = a
		}
	}
}

func TestGlyphExhaustiveChannel(t *testing.T) {
	if os.Getenv("VOA_GLYPH_EXHAUSTIVE") == "" {
		t.Skip("VOA_GLYPH_EXHAUSTIVE=1")
	}
	var linear [256]float64
	for i := range linear {
		linear[i] = decodeRef(uint8(i))
	}
	maxErr, n := 0, 0
	for bg := range 256 {
		for fg := range 256 {
			for a := range 256 {
				x := float64(a) / 255
				got := int(linearGlyphChannel(uint8(bg), uint8(fg), uint8(a)))
				want := int(encodeRef(linear[fg]*x + linear[bg]*(1-x)))
				d := got - want
				if d < 0 {
					d = -d
				}
				maxErr = max(maxErr, d)
				if d != 0 {
					n++
				}
			}
		}
	}
	if maxErr > 1 {
		t.Fatal("exhaustive error", maxErr)
	}
	t.Logf("all 16,777,216 sRGB channel combinations, max error %d, %d rounded differently", maxErr, n)
}

func TestGlyphMaskPaletteAndClipping(t *testing.T) {
	const w, h = 137, 79
	rng := rand.New(rand.NewSource(857))
	f, ref := New(w, h), New(w, h)
	blender := &GlyphBlender{}
	for frame := range 120 {
		for i := range f.Pixels {
			var bg uint32 = 0xfff3f4f6
			if frame%2 == 0 {
				bg = 0xff000000 | uint32(rng.Intn(1<<24))
			}
			f.Pixels[i] = bg
			ref.Pixels[i] = bg
		}
		blender.Contrast = GlyphContrast(frame%145 - 72)
		for j := range 30 {
			x, y := rng.Intn(w+20)-10, rng.Intn(h+20)-10
			mw, mh := rng.Intn(19)+1, rng.Intn(13)+1
			coverage := make([]byte, mw*mh)
			for i := range coverage {
				if i%3 != 0 {
					coverage[i] = byte(rng.Intn(256))
				}
			}
			mask := NewMask(mw, mh, coverage)
			color := uint32(rng.Intn(1 << 24))
			clip := image.Rect(4+j%3, 3, w-4, h-3)
			f.PaintGlyphMask(x, y, mask, color, clip, blender)
			r := image.Rect(x, y, x+mw, y+mh).Intersect(clip).Intersect(image.Rect(0, 0, w, h))
			for yy := r.Min.Y; yy < r.Max.Y; yy++ {
				for xx := r.Min.X; xx < r.Max.X; xx++ {
					a := GlyphAdjustedCoverage(coverage[(yy-y)*mw+xx-x], blender.Contrast)
					i := yy*w + xx
					ref.Pixels[i] = BlendGlyphRGB(ref.Pixels[i], color, a, a, a)
				}
			}
		}
		if !slices.Equal(f.Pixels, ref.Pixels) {
			t.Fatal("cached palette or clipping difference", frame)
		}
	}
	t.Log("3,600 clipped, overlapping masks with varying colors/backgrounds/contrast: exact cached vs uncached")
}

var glyphBenchSink uint32

func BenchmarkGlyphCoverage(b *testing.B) {
	const n = 8192
	rng := rand.New(rand.NewSource(11))
	d := make([]uint32, n)
	a := make([]uint8, n)
	for i := range d {
		d[i] = 0xff000000 | uint32(rng.Intn(1<<24))
		a[i] = uint8(rng.Intn(256))
	}
	for _, variant := range []string{"encoded", "linear", "flat-palette"} {
		b.Run(variant, func(b *testing.B) {
			b.ReportAllocs()
			c := uint32(0x0f172a)
			blender := &GlyphBlender{}
			p := blender.palette(c, 0xfff3f4f6)
			var out uint32
			b.ResetTimer()
			for range b.N {
				for j, v := range a {
					switch variant {
					case "encoded":
						out ^= blend(d[j], c, v)
					case "linear":
						out ^= BlendGlyphRGB(d[j], c, v, v, v)
					default:
						out ^= p.pixels[v]
					}
				}
			}
			glyphBenchSink = out
			b.ReportMetric(float64(n), "pixels/op")
		})
	}
}

func TestAdaptiveGlyphContrastPolicy(t *testing.T) {
	light, dark := uint32(0xffffff), uint32(0x0f172a)
	if AdaptiveGlyphContrast(dark, light, 10) <= 0 || AdaptiveGlyphContrast(light, dark, 10) >= 0 {
		t.Fatal("wrong polarity")
	}
	if AdaptiveGlyphContrast(dark, light, 20) != 0 || AdaptiveGlyphContrast(dark, light, 10) <= AdaptiveGlyphContrast(dark, light, 16) {
		t.Fatal("size taper")
	}
	if AdaptiveGlyphContrast(light, light, 10) != 0 || AdaptiveGlyphContrast(dark, light, math.NaN()) != 0 {
		t.Fatal("invalid/no contrast")
	}
	blender := &GlyphBlender{Adaptive: true}
	mask := NewMask(2, 1, []byte{128, 128})
	commands := []Command{
		{Glyph: true, GlyphPPEM: 10, Mask: mask, X: 0, Y: 0, Color: dark, Clip: image.Rect(0, 0, 3, 3)},
		{Mask: mask, X: 0, Y: 1, Color: dark, Clip: image.Rect(0, 0, 3, 3)},
	}
	target := New(3, 3)
	target.Clear(light)
	target.PaintTypography(commands, &CornerCache{}, blender)
	a := GlyphAdjustedCoverage(128, AdaptiveGlyphContrast(dark, light, 10))
	if target.Pixels[0] != BlendGlyphRGB(light, dark, a, a, a) {
		t.Fatal("adaptive profile not applied")
	}
	if target.Pixels[3] != blend(light, dark, 128) {
		t.Fatal("vector coverage incorrectly affected by text profile")
	}
	t.Logf("10ppem optical edge correction, dark-on-light=%d, light-on-dark=%d, conservative taper at 20ppem", AdaptiveGlyphContrast(dark, light, 10), AdaptiveGlyphContrast(light, dark, 10))
}
