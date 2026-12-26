//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

func validLCDContext(order TextPixelOrder) TextAAContext {
	return TextAAContext{Order: order, LCDRequested: true, OpaqueFinal: true, AxisAligned: true, OneToOne: true, IntegralPlacement: true, KnownSDRsRGB: true, OpacityKnown: true, Opacity: 1}
}

func TestAdaptiveAASelection(t *testing.T) {
	if SelectTextAA(TextAAContext{}) != TextGray {
		t.Fatal("unknown display opted into LCD")
	}
	rgb := validLCDContext(TextPixelRGB)
	bgr := validLCDContext(TextPixelBGR)
	if SelectTextAA(rgb) != TextLCDRGB || SelectTextAA(bgr) != TextLCDBGR {
		t.Fatal("known output rejected")
	}
	switches := []func(c *TextAAContext){
		func(c *TextAAContext) { c.Order = TextPixelUnknown },
		func(c *TextAAContext) { c.Order = TextPixelOrder(44) },
		func(c *TextAAContext) { c.LCDRequested = false },
		func(c *TextAAContext) { c.OpaqueFinal = false },
		func(c *TextAAContext) { c.AxisAligned = false },
		func(c *TextAAContext) { c.OneToOne = false },
		func(c *TextAAContext) { c.IntegralPlacement = false },
		func(c *TextAAContext) { c.KnownSDRsRGB = false },
		func(c *TextAAContext) { c.OpacityKnown = false },
		func(c *TextAAContext) { c.Opacity = .99 },
		func(c *TextAAContext) { c.Opacity = math.NaN() },
	}
	for i, change := range switches {
		c := rgb
		change(&c)
		if SelectTextAA(c) != TextGray {
			t.Fatal("unsafe LCD setting accepted", i)
		}
	}
	if StemDarkeningStrength(8, .125) != 8 || StemDarkeningStrength(12, 10) != 16 || StemDarkeningStrength(22, .2) != 0 || StemDarkeningStrength(7, .2) != 0 {
		t.Fatal("darkening policy")
	}
}

func TestAdaptiveLCDMaskFilter(t *testing.T) {
	// Independent integer-index oracle: scatter each source sample into the
	// five-tap convolution, then group three samples per physical pixel.
	raw := nativeCoverage{left: -4, w: 13, h: 3, alpha: make([]byte, 39)}
	for i := range raw.alpha {
		raw.alpha[i] = byte((i*197 + 23) % 256)
	}
	rgb := filterLCD(raw, TextLCDRGB)
	bgr := filterLCD(raw, TextLCDBGR)
	if rgb.Width != bgr.Width || rgb.Left != bgr.Left || rgb.Height != bgr.Height {
		t.Fatal("order changed geometry")
	}
	kernel := [5]int{8, 77, 86, 77, 8}
	oracle := make([]int, len(rgb.RGB))
	for y := 0; y < raw.h; y++ {
		for sx := 0; sx < raw.w; sx++ {
			sample := raw.left + sx - 3*rgb.Left
			for j, k := range kernel {
				offset := sample + j - 2
				if offset >= 0 && offset < rgb.Width*3 {
					oracle[y*rgb.Width*3+offset] += k * int(raw.alpha[y*raw.w+sx])
				}
			}
		}
	}
	for i, v := range oracle {
		if rgb.RGB[i] != uint8((v+128)/256) {
			t.Fatal("FIR filter differs", i, v, rgb.RGB[i])
		}
	}
	for i := 0; i < len(rgb.RGB); i += 3 {
		if rgb.RGB[i] != bgr.RGB[i+2] || rgb.RGB[i+1] != bgr.RGB[i+1] || rgb.RGB[i+2] != bgr.RGB[i] {
			t.Fatal("RGB/BGR swap mismatch")
		}
	}
}

func refLinear(v float64) float64 {
	v /= 255
	if v <= .04045 {
		return v / 12.92
	}
	return math.Pow((v+.055)/1.055, 2.4)
}
func refEncoded(v float64) uint8 {
	if v <= .0031308 {
		return uint8(math.Round(v * 12.92 * 255))
	}
	return uint8(math.Round((1.055*math.Pow(v, 1/2.4) - .055) * 255))
}

func TestAdaptiveLCDFinalBlend(t *testing.T) {
	m := LCDGlyphMask{Width: 2, Height: 2, Mode: TextLCDRGB, RGB: []uint8{0, 127, 255, 240, 4, 60, 1, 2, 3, 255, 255, 255}}
	c := validLCDContext(TextPixelRGB)
	s := ownraster.New(4, 4)
	s.Clear(0x347ea8)
	before := slices.Clone(s.Pixels)
	if e := BlendLCDMask(s, m, 1, 1, 0x8a3fea, image.Rect(0, 0, 4, 4), c); e != nil {
		t.Fatal(e)
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			got := s.Pixels[y*4+x]
			if x < 1 || x > 2 || y < 1 || y > 2 {
				if got != before[y*4+x] {
					t.Fatal("outside mask modified")
				}
				continue
			}
			i := ((y-1)*2 + x - 1) * 3
			channels := [3][2]uint8{{0x34, 0x8a}, {0x7e, 0x3f}, {0xa8, 0xea}}
			want := uint32(0xff000000)
			for j, ch := range channels {
				a := float64(m.RGB[i+j]) / 255
				k := refEncoded(refLinear(float64(ch[0]))*(1-a) + refLinear(float64(ch[1]))*a)
				want |= uint32(k) << uint(16-8*j)
			}
			if got != want {
				t.Fatalf("linear per-channel blend %08x != %08x", got, want)
			}
		}
	}
	s.Pixels[2*4+2] = 0x80347ea8
	before = slices.Clone(s.Pixels)
	if e := BlendLCDMask(s, m, 1, 1, 0x111111, image.Rect(0, 0, 4, 4), c); e == nil || !slices.Equal(s.Pixels, before) {
		t.Fatal("nonopaque target not rejected atomically")
	}
	wrong := validLCDContext(TextPixelBGR)
	if e := BlendLCDMask(s, m, 1, 1, 0x111111, image.Rect(0, 0, 4, 4), wrong); e == nil {
		t.Fatal("wrong stripe order accepted")
	}
}

func saveAdaptiveImage(t *testing.T, path string, s *ownraster.Surface) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, s.Image()); e != nil {
		t.Fatal(e)
	}
}
func grayMaskPaint(s *ownraster.Surface, m nativeCoverage, x, y int, color uint32) {
	for iy := 0; iy < m.h; iy++ {
		for ix := 0; ix < m.w; ix++ {
			px, py := x+m.left+ix, y+m.top+iy
			if px < 0 || px >= s.W || py < 0 || py >= s.H {
				continue
			}
			cov := m.alpha[iy*m.w+ix]
			i := py*s.W + px
			s.Pixels[i] = ownraster.BlendGlyphRGB(s.Pixels[i], color, cov, cov, cov)
		}
	}
}

func TestAdaptiveRealText(t *testing.T) {
	dir := os.Getenv("VOA_ADAPTIVE_TEXT_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_ADAPTIVE_TEXT_CAPTURE")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	w, e := Open("Adaptive LCD and grayscale", 100, 100)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	dst := ownraster.New(1000, 360)
	dst.Clear(0xfafafa)
	dark := image.Rect(510, 0, 1000, 360)
	dst.Fill(ownraster.Rect{X: 510, W: 490, H: 360}, 0x11151b)
	// Both backgrounds render the exact same shaped glyph sequence:
	// gray, filtered RGB LCD, filtered BGR LCD, and native outline expansion.
	samples := []string{"Invoice #24012 — Northstar Studio", "Efficiency / office / AVATAR / 0.99%", "a e o g O B 8 9 6 0"}
	orders := []TextPixelOrder{TextPixelUnknown, TextPixelRGB, TextPixelBGR, TextPixelUnknown}
	colors := []uint32{0x101116, 0xf4f7fc}
	differing := 0
	ink := 0
	for row, order := range orders {
		for side, color := range colors {
			clip := image.Rect(0, 0, 510, 360)
			xstart := 16.25
			if side == 1 {
				clip = dark
				xstart += 510
			}
			for i, sample := range samples {
				k := fontKey{size: float64(11 + i*2)}
				run, e := a.shape(k, sample)
				if e != nil {
					t.Fatal(e)
				}
				baseline := 27 + row*85 + i*23
				for _, g := range run.glyphs {
					q, gx, gy := glyphPosition(k, g, xstart, float64(baseline))
					if order == TextPixelUnknown {
						strength := 0
						if row == 3 {
							strength = StemDarkeningStrength(k.size, .18)
						}
						m, e := a.rasterOutline(k, g, q.phase, 1, strength)
						if e != nil {
							t.Fatal(e)
						}
						if m.advanceBefore != m.advanceAfter {
							t.Fatal("outline expansion changed advance")
						}
						grayMaskPaint(dst, m, gx, gy, color)
					} else {
						c := validLCDContext(order)
						m, e := a.rasterLCDGlyph(k, g, q.phase, c)
						if e != nil {
							t.Fatal(e)
						}
						for i := 0; i < len(m.RGB); i += 3 {
							if m.RGB[i] != m.RGB[i+1] || m.RGB[i] != m.RGB[i+2] {
								differing++
							}
							ink += int(m.RGB[i]) + int(m.RGB[i+1]) + int(m.RGB[i+2])
						}
						if e = BlendLCDMask(dst, m, gx+m.Left, gy+m.Top, color, clip, c); e != nil {
							t.Fatal(e)
						}
					}
				}
			}
		}
	}
	if differing < 100 || ink == 0 {
		t.Fatal("no genuine channel-specific native coverage", differing, ink)
	}
	t.Logf("real FT filtered RGB/BGR coverage: %d channel-differing pixels, ink=%d", differing, ink)
	saveAdaptiveImage(t, filepath.Join(dir, "adaptive-actual.png"), dst)
	// Same .18px geometric strengthening is measured against baseline from
	// the *same* outline and native renderer. The enclosed counter must survive.
	for _, size := range []float64{9, 11, 13, 15, 18} {
		k := fontKey{size: size}
		for _, letter := range []string{"o", "e", "a", "B", "8", "O"} {
			r, e := a.shape(k, letter)
			if e != nil || len(r.glyphs) != 1 {
				t.Fatal(letter, e)
			}
			g := r.glyphs[0]
			m, e := a.rasterOutline(k, g, 1, 1, 0)
			if e != nil {
				t.Fatal(e)
			}
			n, e := a.rasterOutline(k, g, 1, 1, StemDarkeningStrength(size, .18))
			if e != nil {
				t.Fatal(e)
			}
			if m.advanceBefore != n.advanceAfter || m.advanceBefore != m.advanceAfter {
				t.Fatal("native advance changed")
			}
			sum := func(v []byte) int {
				total := 0
				for _, a := range v {
					total += int(a)
				}
				return total
			}
			msum, nsum := sum(m.alpha), sum(n.alpha)
			if nsum <= msum || float64(nsum-msum) > float64(msum)*.5 {
				t.Fatalf("unreasonable outline expansion %g %q: %d -> %d", size, letter, msum, nsum)
			}
			countersBefore, componentsBefore := enclosedClear(m)
			countersAfter, componentsAfter := enclosedClear(n)
			if countersBefore > 0 && (countersAfter == 0 || componentsAfter < componentsBefore) {
				t.Fatalf("outline closed clear counters %g %q", size, letter)
			}
			t.Logf("%.0fpx %s: ink %d → %d, enclosed clear pixels %d → %d, components %d → %d, native advances %d preserved", size, letter, msum, nsum, countersBefore, countersAfter, componentsBefore, componentsAfter, m.advanceBefore)
		}
	}
}

// Flood exterior away; count clear/near-clear pixels that are enclosed by
// stroke pixels over half coverage, not merely pixels in the bounding box.
func enclosedClear(m nativeCoverage) (int, int) {
	w, h := m.w+2, m.h+2
	seen := make([]bool, w*h)
	bg := func(x, y int) bool { return x <= 0 || y <= 0 || x >= w-1 || y >= h-1 || m.alpha[(y-1)*m.w+x-1] < 128 }
	qs := []image.Point{{X: 0, Y: 0}}
	seen[0] = true
	for i := 0; i < len(qs); i++ {
		p := qs[i]
		for _, d := range []image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
			q := p.Add(d)
			if q.X >= 0 && q.X < w && q.Y >= 0 && q.Y < h && !seen[q.Y*w+q.X] && bg(q.X, q.Y) {
				seen[q.Y*w+q.X] = true
				qs = append(qs, q)
			}
		}
	}
	count, components := 0, 0
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			if !bg(x, y) || seen[y*w+x] {
				continue
			}
			components++
			seen[y*w+x] = true
			queue := []image.Point{{X: x, Y: y}}
			for i := 0; i < len(queue); i++ {
				count++
				for _, d := range []image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
					q := queue[i].Add(d)
					if q.X > 0 && q.X < w-1 && q.Y > 0 && q.Y < h-1 && !seen[q.Y*w+q.X] && bg(q.X, q.Y) {
						seen[q.Y*w+q.X] = true
						queue = append(queue, q)
					}
				}
			}
		}
	}
	return count, components
}

func BenchmarkAdaptiveNativeMask(b *testing.B) {
	if os.Getenv("VOA_ADAPTIVE_TEXT_CAPTURE") == "" {
		b.Skip("set VOA_ADAPTIVE_TEXT_CAPTURE")
	}
	w, e := Open("Adaptive raster bench", 100, 100)
	if e != nil {
		b.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		b.Fatal(e)
	}
	defer a.Close()
	k := fontKey{size: 13}
	run, e := a.shape(k, "Invoice #24012")
	if e != nil {
		b.Fatal(e)
	}
	for _, mode := range []TextAA{TextGray, TextLCDRGB} {
		b.Run(fmt.Sprint(mode), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				g := run.glyphs[i%len(run.glyphs)]
				if mode == TextGray {
					if _, e := a.rasterOutline(k, g, uint8(i%4), 1, 0); e != nil {
						b.Fatal(e)
					}
				} else {
					if _, e := a.rasterLCDGlyph(k, g, uint8(i%4), validLCDContext(TextPixelRGB)); e != nil {
						b.Fatal(e)
					}
				}
			}
		})
	}
}

func TestAdaptiveOpticalSize(t *testing.T) {
	dir := os.Getenv("VOA_OPTICAL_FONT_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_OPTICAL_FONT_CAPTURE and register synthetic optical probe")
	}
	w, e := Open("Optical font test", 100, 80)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	k := fontKey{size: 24, family: "Voa Optical Probe"}
	small, axis, e := a.resolveOpticalAt(k, 4)
	if e != nil || !axis.supported || axis.min != 8 || axis.defaultSize != 14 || axis.max != 72 || small.variations != "opsz=8" {
		t.Fatal("optical axis metadata/clamp", small, axis, e)
	}
	large, _, e := a.resolveOpticalAt(k, 100)
	if e != nil || large.variations != "opsz=72" {
		t.Fatal("upper clamp", large, e)
	}
	override := fontKey{size: 24, family: k.family, variations: "opsz=21,wght=400"}
	if got, _, e := a.resolveOpticalAt(override, 8); e != nil || got != override {
		t.Fatal("explicit override not preserved", got, e)
	}
	static := fontKey{size: 24, family: "DejaVu Sans"}
	if got, axis, e := a.resolveOpticalAt(static, 12); e != nil || got != static || axis.supported {
		t.Fatal("static face acquired artificial axis", got, axis, e)
	}
	// The selected axis comes from logical DIPs rather than device zoom.
	k1 := fontKey{size: 16, family: k.family}
	w.metrics.Scale = 1
	base, e := a.shape(k1, "HAI HAI")
	if e != nil || base.resolvedFont.variations != "opsz=12" {
		t.Fatal("automatic font at semantic 12pt", base.resolvedFont, e)
	}
	caret := a.glyphCaretX(k1, "HAI HAI", base, 2)
	w.metrics.Scale = 2
	k2 := k1
	k2.size = 32
	high, e := a.shape(k2, "HAI HAI")
	if e != nil || high.resolvedFont.variations != base.resolvedFont.variations || high.glyphs[0].face == base.glyphs[0].face || math.Abs(high.width/base.width-2) > .01 {
		t.Fatal("DPI changed optical design or wrong face cache", base, high, e)
	}
	if got := a.glyphCaretX(k1, "HAI HAI", base, 2); got != caret {
		t.Fatal("cached caret used changed DPI axis", caret, got)
	}
	w.metrics.Scale = 1
	p := NewOwnPainter(a)
	defer p.Close()
	adaptive := NewAdaptiveTextPainter(p)
	surface := ownraster.New(900, 280)
	surface.Clear(0xffffff)
	keys := []fontKey{small, k, large}
	var widths, coverage []float64
	var faceIDs []uint32
	for i, f := range keys {
		run, e := a.shape(f, "HAI HAI")
		if e != nil {
			t.Fatal(e)
		}
		if len(run.glyphs) == 0 || run.glyphs[0].id == 0 {
			t.Fatal("optical face missing glyph")
		}
		g := run.glyphs[0]
		mask, e := a.rasterOutline(f, g, 0, 1, 0)
		if e != nil {
			t.Fatal(e)
		}
		sum := 0
		for _, c := range mask.alpha {
			sum += int(c)
		}
		widths = append(widths, run.width)
		coverage = append(coverage, float64(sum))
		faceIDs = append(faceIDs, g.face)
		n := &Node{Kind: "text", Label: "HAI HAI", Bounds: Rect{X: 40, Y: float64(20 + 85*i), W: 820, H: 70}, Style: style.Style{Size: 48, FG: 0x10151b, FontFamily: f.family, FontVariations: run.resolvedFont.variations}}
		if _, e = adaptive.PaintLabel(surface, n, TextAAContext{}, 0); e != nil {
			t.Fatal(e)
		}
	}
	if !(widths[0] > widths[1] && widths[1] > widths[2]) || !(coverage[0] > coverage[1] && coverage[1] > coverage[2]) || faceIDs[0] == faceIDs[1] || faceIDs[1] == faceIDs[2] {
		t.Fatal("actual optical axis did not change face metrics and mask", widths, coverage, faceIDs)
	}
	t.Logf("opsz 8, automatic 18, 72 at the same 24 physical px: width=%v, H coverage=%v, face ids=%v; intended 12pt unchanged at 16px / 32px DPI scale 1/2", widths, coverage, faceIDs)
	saveAdaptiveImage(t, filepath.Join(dir, "optical-axis-native.png"), surface)
}

func TestAdaptivePainterFallback(t *testing.T) {
	dir := os.Getenv("VOA_ADAPTIVE_TEXT_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_ADAPTIVE_TEXT_CAPTURE")
	}
	w, e := Open("Adaptive final path", 100, 80)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	defer p.Close()
	ad := NewAdaptiveTextPainter(p)
	root := scene.Text("Invoice #24012 — 0.99%", "text-xs text-zinc-950")
	root.Bounds = Rect{X: .25, Y: 0, W: 350, H: 30}
	target := ownraster.New(350, 30)
	target.Clear(0xffffff)
	st, e := ad.PaintLabel(target, root, TextAAContext{}, 0)
	if e != nil || st.Gray == 0 || st.LCD != 0 || st.Darkened != 0 {
		t.Fatal("unknown default not gray", e, st)
	}
	want := slices.Clone(target.Pixels)
	// A transformed / unsupported display request takes the same native gray
	// path, rather than painting chromatic masks into reusable surfaces.
	c := validLCDContext(TextPixelRGB)
	c.OneToOne = false
	target.Clear(0xffffff)
	st, e = ad.PaintLabel(target, root, c, 0)
	if e != nil || st.LCD != 0 || !slices.Equal(target.Pixels, want) {
		t.Fatal("transformed fallback differs from default", e, st)
	}
	c = validLCDContext(TextPixelRGB)
	c.Opacity = .5
	target.Clear(0xffffff)
	st, e = ad.PaintLabel(target, root, c, 0)
	if e != nil || st.LCD != 0 || slices.Equal(target.Pixels, want) {
		t.Fatal("opacity did not produce attenuated grayscale", e, st)
	}
	for i, got := range target.Pixels {
		for _, shift := range []uint{16, 8, 0} {
			if uint8(got>>shift) < uint8(want[i]>>shift) {
				t.Fatal("attenuating dark text darkened it", i)
			}
		}
	}

	c = validLCDContext(TextPixelRGB)
	target.Clear(0xffffff)
	st, e = ad.PaintLabel(target, root, c, 0)
	if e != nil || st.LCD == 0 || st.Fallbacks > 0 || slices.Equal(target.Pixels, want) || st.MaskBytes <= 0 {
		t.Fatal("native LCD path not used", e, st)
	}
	lcd := slices.Clone(target.Pixels)
	target.Clear(0xffffff)
	st, e = ad.PaintLabel(target, root, c, 0)
	if e != nil || st.CacheHits != st.LCD || !slices.Equal(target.Pixels, lcd) {
		t.Fatal("warm LCD cache identity mismatch", e, st)
	}
	t.Logf("warm eligible LCD native painter: %+v", st)
	target.Clear(0xffffff)
	st, e = ad.PaintLabel(target, root, TextAAContext{}, .18)
	if e != nil || st.Darkened == 0 || slices.Equal(target.Pixels, want) {
		t.Fatal("darkened actual native painter not used", e, st)
	}
	darkened := slices.Clone(target.Pixels)
	ad.AdaptiveContrast = true
	target.Clear(0xffffff)
	if _, e = ad.PaintLabel(target, root, TextAAContext{}, .18); e != nil || !slices.Equal(target.Pixels, darkened) {
		t.Fatal("outline darkening double-compensated", e)
	}
	target.Clear(0xffffff)
	if _, e = ad.PaintLabel(target, root, TextAAContext{}, 0); e != nil || slices.Equal(target.Pixels, want) {
		t.Fatal("ordinary gray opt-in ignored", e)
	}
	target.Clear(0xffffff)
	if _, e = ad.PaintLabel(target, root, c, 0); e != nil || !slices.Equal(target.Pixels, lcd) {
		t.Fatal("LCD contrast incorrectly changed", e)
	}

}

func TestAdaptiveLabeledSpecimen(t *testing.T) {
	dir := os.Getenv("VOA_ADAPTIVE_TEXT_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_ADAPTIVE_TEXT_CAPTURE")
	}
	w, e := Open("Adaptive final text specimen", 100, 80)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	defer p.Close()
	ad := NewAdaptiveTextPainter(p)
	dst := ownraster.New(1000, 440)
	dst.Clear(0xf8fafc)
	dst.Fill(ownraster.Rect{X: 500, W: 500, H: 440}, 0x141923)
	type sample struct {
		label string
		c     TextAAContext
		dark  float64
	}
	rows := []sample{
		{"1  GRAYSCALE / DEFAULT", TextAAContext{}, 0},
		{"2  LCD / RGB STRIPES", validLCDContext(TextPixelRGB), 0},
		{"3  LCD / BGR STRIPES", validLCDContext(TextPixelBGR), 0},
		{"4  GRAYSCALE / +0.18px OUTLINE", TextAAContext{}, .18},
	}
	for row, r := range rows {
		for side := 0; side < 2; side++ {
			x := 24.25 + float64(side*500)
			y := float64(8 + row*108)
			fg := uint32(0x141923)
			muted := uint32(0x405167)
			if side == 1 {
				fg = 0xf4f6fc
				muted = 0xb4c1d8
			}
			head := &Node{Kind: "text", Label: r.label, Bounds: Rect{X: x, Y: y, W: 452, H: 23}, Style: style.Style{Size: 13, Bold: true, FG: style.Color(muted)}}
			if _, e := ad.PaintLabel(dst, head, TextAAContext{}, 0); e != nil {
				t.Fatal(e)
			}
			for i, txt := range []string{"Invoice #24012 • Northstar Studio", "Efficiency / office / AVATAR — 99.9%", "Português / العربية / 日本語"} {
				n := &Node{Kind: "text", Label: txt, Bounds: Rect{X: x, Y: y + 25 + float64(i*23), W: 452, H: 22}, Style: style.Style{Size: float64(11 + i*2), FG: style.Color(fg)}}
				if _, e := ad.PaintLabel(dst, n, r.c, r.dark); e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	saveAdaptiveImage(t, filepath.Join(dir, "adaptive-painter-native.png"), dst)
}

func BenchmarkAdaptiveWarmLabel(b *testing.B) {
	if os.Getenv("VOA_ADAPTIVE_TEXT_CAPTURE") == "" {
		b.Skip("set VOA_ADAPTIVE_TEXT_CAPTURE")
	}
	w, e := Open("Warm adaptive label", 100, 80)
	if e != nil {
		b.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		b.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	defer p.Close()
	ad := NewAdaptiveTextPainter(p)
	n := scene.Text("Invoice #24012 • Northstar Studio", "text-xs text-zinc-950")
	n.Bounds = Rect{X: .25, Y: 0, W: 350, H: 30}
	dst := ownraster.New(350, 30)
	for _, c := range []TextAAContext{{}, validLCDContext(TextPixelRGB)} {
		dst.Clear(0xffffff)
		if _, e := ad.PaintLabel(dst, n, c, 0); e != nil {
			b.Fatal(e)
		}
		b.Run(fmt.Sprint(SelectTextAA(c)), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				dst.Clear(0xffffff)
				if _, e := ad.PaintLabel(dst, n, c, 0); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}
