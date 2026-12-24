package gpuraster

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func lineQuad(a, b ownraster.Point) Quadratic { return Quadratic{a, pt((a.X+b.X)*.5, (a.Y+b.Y)*.5), b} }
func syntheticGlyphs() []GlyphOutline {
	// Polygon with hole, quadratic bowl, reversed contour and y extrema.
	outer := []Quadratic{lineQuad(pt(0, 0), pt(0, -1)), lineQuad(pt(0, -1), pt(1, -1)), lineQuad(pt(1, -1), pt(1, 0)), lineQuad(pt(1, 0), pt(0, 0))}
	inner := []Quadratic{lineQuad(pt(.25, -.25), pt(.75, -.25)), lineQuad(pt(.75, -.25), pt(.75, -.75)), lineQuad(pt(.75, -.75), pt(.25, -.75)), lineQuad(pt(.25, -.75), pt(.25, -.25))}
	o := append(outer, inner...)
	bowl := []Quadratic{{pt(0, -.5), pt(.1, -1.4), pt(.8, -.7)}, {pt(.8, -.7), pt(1.2, .2), pt(.1, .1)}, {pt(.1, .1), pt(0, .1), pt(0, -.5)}}
	return []GlyphOutline{{o}, {bowl}}
}
func TestGlyphCache(t *testing.T) {
	if unsafe.Sizeof(cachedGlyph{}) != 64 || unsafe.Sizeof(cachedCurve{}) != 64 || unsafe.Sizeof(packedGlyphInstance{}) != 128 || unsafe.Sizeof(glyphBand{}) != 8 {
		t.Fatal("glyph std430 packing mismatch")
	}
	c, e := NewGlyphCache(syntheticGlyphs(), 8)
	if e != nil {
		t.Fatal(e)
	}
	st := c.Stats()
	if st.Glyphs != 2 || st.Bands != 16 || st.Curves < 8 {
		t.Fatalf("unexpected cache %+v", st)
	}
	for _, b := range c.bands {
		for i := b.Offset + 1; i < b.Offset+b.Count; i++ {
			if c.curves[c.indices[i-1]].MaxX < c.curves[c.indices[i]].MaxX {
				t.Fatal("unsorted band")
			}
		}
	}
	var f glyphFrame
	draw := GlyphDraw{Glyph: 0, Transform: Affine{XX: 16, YY: 16, X: 2, Y: 18}, Color: 0, Opacity: 255}
	if _, e = c.packFrame(&f, 25, 25, []GlyphDraw{draw}); e != nil {
		t.Fatal(e)
	}
	if _, e = c.packFrame(&f, 25, 25, nil); e != nil || len(f.references) != 0 {
		t.Fatal("stale instance references")
	}
	draw.Transform.XX = 0
	if _, e = c.packFrame(&f, 25, 25, []GlyphDraw{draw}); e == nil {
		t.Fatal("singular transform accepted")
	}
}

func bezier(q Quadratic, t float64) ownraster.Point {
	u := 1 - t
	return pt(u*u*q.A.X+2*u*t*q.C.X+t*t*q.B.X, u*u*q.A.Y+2*u*t*q.C.Y+t*t*q.B.Y)
}

// Independent oracle uses original unsplit curves, not GPU cache bands or the
// shader's quadratic root formula. Split parameter intervals analytically at
// y-extrema and find each crossing by bisection on original Bézier evaluation.
func oracleInside(out GlyphOutline, p ownraster.Point, rule ownraster.FillRule) bool {
	wind := 0
	for _, q := range out.Curves {
		if p.X >= max(q.A.X, q.C.X, q.B.X) || p.Y < min(q.A.Y, q.C.Y, q.B.Y) || p.Y >= max(q.A.Y, q.C.Y, q.B.Y) {
			continue
		}
		ts := [3]float64{0, 1, 1}
		den := q.A.Y - 2*q.C.Y + q.B.Y
		if den != 0 {
			ext := (q.A.Y - q.C.Y) / den
			if ext > 0 && ext < 1 {
				ts = [3]float64{0, ext, 1}
			}
		}
		for i := 0; i < 2; i++ {
			lo, hi := ts[i], ts[i+1]
			if lo == hi {
				continue
			}
			a, b := bezier(q, lo), bezier(q, hi)
			if a.Y == b.Y || p.Y < min(a.Y, b.Y) || p.Y >= max(a.Y, b.Y) {
				continue
			}
			sign := 1
			if b.Y < a.Y {
				sign = -1
			}
			if p.X < min(q.A.X, q.C.X, q.B.X) {
				wind += sign
				continue
			}
			// Endpoints on the sample ray are handled by half-open y rules.
			var x float64
			if p.Y == a.Y {
				x = a.X
			} else if p.Y == b.Y {
				x = b.X
			} else {
				for step := 0; step < 54; step++ {
					mid := (lo + hi) * .5
					y := bezier(q, mid).Y
					if (sign > 0 && y < p.Y) || (sign < 0 && y > p.Y) {
						lo = mid
					} else {
						hi = mid
					}
				}
				x = bezier(q, (lo+hi)*.5).X
			}
			if p.X < x {
				wind += sign
			}
		}
	}
	if rule == ownraster.EvenOdd {
		return wind%2 != 0
	}
	return wind != 0
}
func oracleRender(s *ownraster.Surface, outlines []GlyphOutline, draws []GlyphDraw, bg uint32) {
	oracleRenderMode(s, outlines, draws, bg, false)
}
func oracleRenderMode(s *ownraster.Surface, outlines []GlyphOutline, draws []GlyphDraw, bg uint32, linear bool) {
	s.Clear(bg)
	for _, d := range draws {
		if d.Opacity == 0 {
			continue
		}
		out := outlines[d.Glyph]
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, q := range out.Curves {
			for _, v := range []ownraster.Point{q.A, q.C, q.B} {
				p := d.Transform.Apply(v)
				x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
			}
		}
		if math.IsInf(x0, 1) {
			continue
		}
		inv, _ := inverse(d.Transform)
		lo, hi := max(0, int(math.Floor(x0))), min(s.W, int(math.Ceil(x1)))
		if hi <= lo {
			continue
		}
		cov := make([]uint8, max(0, hi-lo))
		for y := max(0, int(math.Floor(y0))); y < min(s.H, int(math.Ceil(y1))); y++ {
			for x := lo; x < hi; x++ {
				n := 0
				for sy := 0; sy < 8; sy++ {
					for sx := 0; sx < 8; sx++ {
						qx := float64(x) + (float64(sx)+.5)/8 - d.Transform.X
						qy := float64(y) + (float64(sy)+.5)/8 - d.Transform.Y
						p := pt(inv[0]*qx+inv[1]*qy, inv[2]*qx+inv[3]*qy)
						if oracleInside(out, p, d.Rule) {
							n++
						}
					}
				}
				cov[x-lo] = uint8((n*255 + 32) / 64)
			}
			if linear {
				for x := lo; x < hi; x++ {
					alpha := uint8((uint32(cov[x-lo])*uint32(d.Opacity) + 127) / 255)
					at := y*s.W + x
					s.Pixels[at] = ownraster.BlendGlyphRGB(s.Pixels[at], d.Color, alpha, alpha, alpha)
				}
			} else {
				ownraster.BlendCoverage(s.Pixels[y*s.W+lo:y*s.W+hi], cov, d.Color, d.Opacity, ownraster.Scalar)
			}
		}
	}
}
func glyphGPU(t *testing.T, w, h int, c *GlyphCache) *GlyphGPU {
	t.Helper()
	g, e := OpenGlyphGPU(w, h, c)
	if e != nil {
		if errors.Is(e, ErrUnavailable) && os.Getenv("VOA_GPU_REQUIRED") == "" {
			t.Skip(e)
		}
		t.Fatal(e)
	}
	t.Logf("GL glyph renderer: %s, %s", g.Renderer, g.Version)
	return g
}
func transform(x, y, scale, angle float64) Affine {
	s, c := math.Sincos(angle)
	return Affine{XX: c * scale, XY: -s * scale, YX: s * scale, YY: c * scale, X: x, Y: y}
}
func checkPixels(t *testing.T, a, b *ownraster.Surface) {
	t.Helper()
	n, maxDiff := 0, 0
	first := ""
	for i, v := range a.Pixels {
		if q := b.Pixels[i]; v != q {
			n++
			if first == "" {
				first = fmt.Sprintf("%d,%d GPU=%08x oracle=%08x", i%a.W, i/a.W, v, q)
			}
			for shift := 0; shift < 24; shift += 8 {
				maxDiff = max(maxDiff, int(math.Abs(float64(int(v>>shift&255)-int(q>>shift&255)))))
			}
		}
	}
	if n != 0 {
		t.Fatalf("%d pixel differences, max channel diff %d; first %s", n, maxDiff, first)
	}
}
func TestGlyphAnalyticExact(t *testing.T) {
	outlines := syntheticGlyphs()
	c, e := NewGlyphCache(outlines, 8)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 76, 55
	g := glyphGPU(t, w, h, c)
	defer g.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	for frame := 0; frame < 6; frame++ {
		theta := float64(frame) * .17
		draws := []GlyphDraw{
			{0, transform(5.17, 44.31, 31.4, theta), 0xffded9ef, 255, ownraster.NonZero},
			{1, transform(29.413, 27.112, 37.1, -.4-theta), 0xff36c4db, 159, ownraster.EvenOdd},
			{0, Affine{XX: -17.4, XY: 3.1, YX: 4.2, YY: 24.1, X: 57.23, Y: 51.11}, 0xffdab239, 197, ownraster.EvenOdd},
		}
		if _, e = g.Render(draws, bg); e != nil {
			t.Fatal(e)
		}
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		oracleRender(b, outlines, draws, bg)
		checkPixels(t, a, b)
	}
	if _, e = g.Render(nil, bg); e != nil {
		t.Fatal(e)
	}
	if e = g.Readback(a.Pixels); e != nil {
		t.Fatal(e)
	}
	b.Clear(bg)
	checkPixels(t, a, b)
	if _, e = g.Render([]GlyphDraw{{Glyph: 4, Opacity: 255}}, bg); e == nil || g.Texture() != 0 {
		t.Fatal("invalid glyph instance published")
	}
}

func TestGlyphComplexRowsFallback(t *testing.T) {
	// A valid directed outline with deliberately many overlapping contours.
	// More than 32 crossings in a subrow exercises the shader's local-ray
	// fallback; more than 64 curves exercises workgroup chunk ownership.
	var outline GlyphOutline
	for i := 0; i < 40; i++ {
		a := float64(i%8) / 64
		b := .8 + float64(i%3)/64
		outline.Curves = append(outline.Curves, lineQuad(pt(a, -1), pt(b, -1)), lineQuad(pt(b, -1), pt(b, 0)), lineQuad(pt(b, 0), pt(a, 0)), lineQuad(pt(a, 0), pt(a, -1)))
	}
	outlines := []GlyphOutline{outline}
	cache, e := NewGlyphCache(outlines, 8)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 28, 26
	g := glyphGPU(t, w, h, cache)
	defer g.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	for _, rule := range []ownraster.FillRule{ownraster.NonZero, ownraster.EvenOdd} {
		draws := []GlyphDraw{{0, transform(3.125, 23.375, 17.2, .1), 0xff98e7b9, 198, rule}}
		if _, e = g.Render(draws, bg); e != nil {
			t.Fatal(e)
		}
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		oracleRender(b, outlines, draws, bg)
		checkPixels(t, a, b)
	}
}
func TestGlyphSampleBoundary(t *testing.T) {
	outlines := syntheticGlyphs()
	c, e := NewGlyphCache(outlines, 8)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 36, 28
	g := glyphGPU(t, w, h, c)
	defer g.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	for _, x := range []float64{4.0625, math.Nextafter(4.0625, math.Inf(-1)), math.Nextafter(4.0625, math.Inf(1))} {
		draws := []GlyphDraw{{0, transform(x, 20.0625, 16, 0), 0xffcbe2fb, 255, ownraster.NonZero}}
		if _, e = g.Render(draws, bg); e != nil {
			t.Fatal(e)
		}
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		oracleRender(b, outlines, draws, bg)
		checkPixels(t, a, b)
	}
}
func TestGlyphLinearLight(t *testing.T) {
	outlines := syntheticGlyphs()
	c, e := NewGlyphCache(outlines, 12)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 76, 55
	g := glyphGPU(t, w, h, c)
	defer g.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	draws := []GlyphDraw{
		{0, transform(5.27, 42.3, 33.1, .14), 0xff171d36, 202, ownraster.NonZero},
		{1, transform(31.131, 21.99, 33.1, -.38), 0xffe0b75f, 179, ownraster.EvenOdd},
		{0, transform(52.32, 36.2, 20.4, .52), 0xff42b4f0, 255, ownraster.NonZero},
	}
	for i, bg := range []uint32{0xfff7f5fa, 0xff10233a, 0xffe1935a} {
		stats, e := g.RenderLinear(draws, bg)
		if e != nil {
			t.Fatal(e)
		}
		if stats.BlendLUTBytes != (256+65536)*4 {
			t.Fatal("persistent LUT not accounted")
		}
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		oracleRenderMode(b, outlines, draws, bg, true)
		checkPixels(t, a, b)
		if i == 0 {
			saveGlyphImage(t, "glyph-linear-fixture.png", a)
		}
		// Switch back to encoded blending without replacing the atlas.
		if _, e = g.Render(draws, bg); e != nil {
			t.Fatal(e)
		}
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		oracleRender(b, outlines, draws, bg)
		checkPixels(t, a, b)
	}
	t.Log("linear-light glyph shader exactly matches ownraster.BlendGlyphRGB; mode switches reuse cache")
}

type fontFixture struct {
	Font   string
	Glyphs []struct {
		Label   string
		Advance float64
		Outline GlyphOutline
	}
}

func readFixture(t *testing.T) fontFixture {
	t.Helper()
	p := os.Getenv("VOA_GLYPH_FIXTURE")
	if p == "" {
		t.Skip("set VOA_GLYPH_FIXTURE to generated local font outline JSON")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	var f fontFixture
	if e = json.Unmarshal(b, &f); e != nil {
		t.Fatal(e)
	}
	return f
}
func outlinesOf(f fontFixture) []GlyphOutline {
	out := make([]GlyphOutline, len(f.Glyphs))
	for i, v := range f.Glyphs {
		out[i] = v.Outline
	}
	return out
}
func textDraws(f fontFixture, s string, x, y, scale, angle float64, color uint32) []GlyphDraw {
	out := []GlyphDraw{}
	sn, cs := math.Sincos(angle)
	advance := 0.
	for _, r := range s {
		if r == ' ' {
			advance += scale * .33
			continue
		}
		for i, g := range f.Glyphs {
			if g.Label == string(r) {
				tr := transform(x+cs*advance, y+sn*advance, scale, angle)
				out = append(out, GlyphDraw{i, tr, color, 255, ownraster.NonZero})
				advance += g.Advance * scale
				break
			}
		}
	}
	return out
}
func curveDraws(outlines []GlyphOutline, draws []GlyphDraw) []ownraster.CurveDraw {
	out := make([]ownraster.CurveDraw, len(draws))
	for i, d := range draws {
		cmds := []ownraster.CurveCommand{}
		cur := ownraster.Point{}
		opened := false
		for _, q := range outlines[d.Glyph].Curves {
			if !opened || cur != q.A {
				if opened {
					cmds = append(cmds, closePath())
				}
				a := d.Transform.Apply(q.A)
				cmds = append(cmds, move(a.X, a.Y))
				opened = true
			}
			c, b := d.Transform.Apply(q.C), d.Transform.Apply(q.B)
			cmds = append(cmds, quad(c.X, c.Y, b.X, b.Y))
			cur = q.B
		}
		if opened {
			cmds = append(cmds, closePath())
		}
		out[i] = path(d.Rule, d.Opacity, d.Color, cmds...)
	}
	return out
}
func diff(a, b []uint32) (int, int, float64) {
	n, md, sum := 0, 0, 0.
	for i, v := range a {
		if q := b[i]; v != q {
			n++
			for shift := 0; shift < 24; shift += 8 {
				d := int(math.Abs(float64(int(v>>shift&255) - int(q>>shift&255))))
				md = max(md, d)
				sum += float64(d)
			}
		}
	}
	return n, md, sum / float64(len(a)*3)
}
func saveGlyphImage(t *testing.T, name string, s *ownraster.Surface) {
	t.Helper()
	dir := os.Getenv("VOA_GLYPH_OUTPUT")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(filepath.Join(dir, name))
	if e != nil {
		t.Fatal(e)
	}
	e = png.Encode(f, s.Image())
	ce := f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if ce != nil {
		t.Fatal(ce)
	}
}
func TestFontGlyphTransform(t *testing.T) {
	font := readFixture(t)
	outlines := outlinesOf(font)
	c, e := NewGlyphCache(outlines, 12)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 192, 104
	g := glyphGPU(t, w, h, c)
	defer g.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	draws := textDraws(font, "Voa gA", 5.371, 60.219, 33.71, .083, 0xffe3edea)
	st, e := g.Render(draws, bg)
	if e != nil {
		t.Fatal(e)
	}
	if e = g.Readback(a.Pixels); e != nil {
		t.Fatal(e)
	}
	oracleRender(b, outlines, draws, bg)
	checkPixels(t, a, b)
	t.Logf("%s transformed glyphs: analytical oracle exact %d pixels, cache stats %+v", font.Font, w*h, st)
	p := curveDraws(outlines, draws)
	r, e := ownraster.NewDynamicComposer(w, h, 16, 2, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if e = r.RenderCurves(b, p, bg, ownraster.Scalar); e != nil {
		t.Fatal(e)
	}
	n, md, mae := diff(a.Pixels, b.Pixels)
	t.Logf("vs 1/16-pixel adaptive flattened CPU: %d/%d differing pixels, max channel difference %d, mean absolute channel difference %.5f", n, w*h, md, mae)
	saveGlyphImage(t, "font-analytic-rotated.png", a)
	saveGlyphImage(t, "font-flattened-rotated.png", b)
}
func TestFontGlyphSpecimen(t *testing.T) {
	f := readFixture(t)
	cache, e := NewGlyphCache(outlinesOf(f), 12)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 600, 350
	g := glyphGPU(t, w, h, cache)
	defer g.Close()
	bg := uint32(0xfff7f9fb)
	ink := uint32(0xff18243a)
	draws := textDraws(f, "Voa", 30.3, 190.2, 140.1, -.23, ink)
	draws = append(draws, textDraws(f, "Ag", 356.3, 185.4, 98.2, .33, 0xff2563eb)...)
	for i, size := range []float64{10, 12, 14, 18, 24} {
		draws = append(draws, textDraws(f, "Voa Agile 0123", 30.25, 226.+float64(i)*26, size, 0, ink)...)
	}
	st, e := g.Render(draws, bg)
	if e != nil {
		t.Fatal(e)
	}
	a := ownraster.New(w, h)
	if e = g.Readback(a.Pixels); e != nil {
		t.Fatal(e)
	}
	t.Logf("actual em-space glyphs at 10–140 px under scale/rotation, cache %d bytes, transfer %d bytes", st.CacheBytes, st.FrameUploadBytes)
	saveGlyphImage(t, "glyph-vector-specimen.png", a)
	if _, e = g.RenderLinear(draws, bg); e != nil {
		t.Fatal(e)
	}
	if e = g.Readback(a.Pixels); e != nil {
		t.Fatal(e)
	}
	saveGlyphImage(t, "glyph-vector-linear-specimen.png", a)
}
func TestFontGlyphBench(t *testing.T) {
	if os.Getenv("VOA_GLYPH_BENCH") == "" {
		t.Skip("set VOA_GLYPH_BENCH=1")
	}
	f := readFixture(t)
	outlines := outlinesOf(f)
	cache, e := NewGlyphCache(outlines, 12)
	if e != nil {
		t.Fatal(e)
	}
	const w, h = 320, 180
	const frames = 10
	scenes := make([][]GlyphDraw, frames+2)
	for i := range scenes {
		for row := 0; row < 3; row++ {
			scenes[i] = append(scenes[i], textDraws(f, "Voa Agile 0123", 10.1, 34.2+float64(row)*46, 24.+math.Sin(float64(i)*.2)*4, float64(i)*.017-.09, 0xffdce9f7)...)
		}
	}
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	var times, cp []time.Duration
	var st GlyphStats
	g := glyphGPU(t, w, h, cache)
	r, e := ownraster.NewDynamicComposer(w, h, 16, 2, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	for i, draws := range scenes {
		now := time.Now()
		st, e = g.Render(draws, bg)
		if e != nil {
			g.Close()
			t.Fatal(e)
		}
		gt := time.Since(now)
		if e = g.Readback(a.Pixels); e != nil {
			g.Close()
			t.Fatal(e)
		}
		now = time.Now()
		if e = r.RenderCurves(b, curveDraws(outlines, draws), bg, ownraster.Scalar); e != nil {
			g.Close()
			t.Fatal(e)
		}
		ct := time.Since(now)
		if i >= 2 {
			times = append(times, gt)
			cp = append(cp, ct)
		}
		if i == len(scenes)-1 {
			n, md, mae := diff(a.Pixels, b.Pixels)
			t.Logf("last frame vs flattened CPU: %d pixels differ, max %d, mean %.5f", n, md, mae)
		}
	}
	g.Close()
	t.Logf("cached quadratic GPU %d instances, %d warm frames median %s max %s; CPU flattened median %s; one-time cache %d B, frame upload %d B (no texture pixels)", st.Instances, frames, median(times), times[len(times)-1], median(cp), st.CacheBytes, st.FrameUploadBytes)
	dynamic := newGPU(t, w, h, 2048)
	times = times[:0]
	var ds Stats
	for i, draws := range scenes {
		now := time.Now()
		p := curveDraws(outlines, draws)
		ds, e = dynamic.Render(p, bg)
		if e != nil {
			t.Fatal(e)
		}
		elapsed := time.Since(now)
		if e = dynamic.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		if e = r.RenderCurves(b, p, bg, ownraster.Scalar); e != nil {
			t.Fatal(e)
		}
		if !slices.Equal(a.Pixels, b.Pixels) {
			t.Fatal("dynamic flattened GPU differs from equivalent CPU")
		}
		if i >= 2 {
			times = append(times, elapsed)
		}
	}
	t.Logf("previous dynamic flatten GPU, same transformed draws: median %s max %s, frame upload %d B", median(times), times[len(times)-1], ds.UploadBytes)
}
