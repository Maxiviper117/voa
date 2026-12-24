package ownraster

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"time"
)

// A deliberately dense reference independent of the run index, SWAR blend,
// cache or separable filter. Its arithmetic is explicit per-channel division,
// and its shadow evaluates a direct two-dimensional convolution.
type layerOracle struct {
	bounds image.Rectangle
	pixels []uint32
}

func newLayerOracle(b image.Rectangle) *layerOracle {
	return &layerOracle{b, make([]uint32, b.Dx()*b.Dy())}
}

func referenceLayerScale(c uint32, opacity uint32) uint32 {
	var r uint32
	for shift := 0; shift < 32; shift += 8 {
		r |= (((c>>shift)&255)*opacity + 127) / 255 << shift
	}
	return r
}

func referenceLayerOver(dst, src uint32) uint32 {
	var r uint32
	for shift := 0; shift < 32; shift += 8 {
		d, s := (dst>>shift)&255, (src>>shift)&255
		r |= (s + (d*(255-(src>>24))+127)/255) << shift
	}
	return r
}

func (dst *layerOracle) put(x, y int, c uint32) {
	pos := image.Pt(x, y)
	if !pos.In(dst.bounds) {
		return
	}
	i := (y-dst.bounds.Min.Y)*dst.bounds.Dx() + x - dst.bounds.Min.X
	dst.pixels[i] = referenceLayerOver(dst.pixels[i], c)
}

func (dst *layerOracle) blit(src *layerOracle, at image.Point, opacity uint8, clip image.Rectangle) {
	for y := src.bounds.Min.Y; y < src.bounds.Max.Y; y++ {
		for x := src.bounds.Min.X; x < src.bounds.Max.X; x++ {
			p := image.Pt(x+at.X, y+at.Y)
			if !p.In(clip) {
				continue
			}
			c := src.pixels[(y-src.bounds.Min.Y)*src.bounds.Dx()+x-src.bounds.Min.X]
			dst.put(p.X, p.Y, referenceLayerScale(c, uint32(opacity)))
		}
	}
}

func referenceLayerBilinear(a, b, c, d uint32, fx, fy uint8) uint32 {
	x, y := uint32(fx), uint32(fy)
	weights := [4]uint32{(256 - x) * (256 - y), x * (256 - y), (256 - x) * y, x * y}
	pixels := [4]uint32{a, b, c, d}
	var out uint32
	for shift := 0; shift < 32; shift += 8 {
		var sum uint32
		for i, p := range pixels {
			sum += ((p >> shift) & 255) * weights[i]
		}
		out |= ((sum + 32768) / 65536) << shift
	}
	return out
}

func (dst *layerOracle) at(x, y int) uint32 {
	if !image.Pt(x, y).In(dst.bounds) {
		return 0
	}
	return dst.pixels[(y-dst.bounds.Min.Y)*dst.bounds.Dx()+x-dst.bounds.Min.X]
}

func (dst *layerOracle) blitPlacement(src *layerOracle, p LayerPlacement, clip image.Rectangle) {
	if p.FractionX == 0 && p.FractionY == 0 {
		dst.blit(src, p.At, p.Opacity, clip)
		return
	}
	// Deliberately visit every viewport pixel and look up four source samples.
	show := dst.bounds.Intersect(clip)
	for y := show.Min.Y; y < show.Max.Y; y++ {
		for x := show.Min.X; x < show.Max.X; x++ {
			sx, sy := x-p.At.X, y-p.At.Y
			filtered := referenceLayerBilinear(src.at(sx, sy), src.at(sx-1, sy), src.at(sx, sy-1), src.at(sx-1, sy-1), p.FractionX, p.FractionY)
			dst.put(x, y, referenceLayerScale(filtered, uint32(p.Opacity)))
		}
	}
}

func (dst *layerOracle) alpha(x, y int) uint32 {
	if !image.Pt(x, y).In(dst.bounds) {
		return 0
	}
	return dst.pixels[(y-dst.bounds.Min.Y)*dst.bounds.Dx()+x-dst.bounds.Min.X] >> 24
}

func referenceLayerRender(l *Layer) *layerOracle {
	body := newLayerOracle(l.bounds)
	for _, op := range l.ops {
		if m := op.Mask; m != nil {
			coverage := m.CoverageImage()
			w, h := m.Bounds.Dx(), m.Bounds.Dy()
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					p := image.Pt(x+op.At.X, y+op.At.Y)
					if op.ClipEnabled && !p.In(op.Clip) {
						continue
					}
					a := (uint32(coverage[y*w+x])*uint32(op.Opacity) + 127) / 255
					body.put(p.X, p.Y, referenceLayerScale(op.Color|0xff000000, a))
				}
			}
		} else if p := op.Child; p.Opacity != 0 {
			clip := l.bounds
			if p.ClipEnabled {
				clip = clip.Intersect(p.Clip)
			}
			body.blitPlacement(referenceLayerRender(p.Layer), p, clip)
		}
	}
	if s := l.shadow; s.Opacity != 0 {
		shadow := l.bounds.Inset(-s.Radius).Add(s.Offset)
		out := newLayerOracle(l.bounds.Union(shadow))
		d := uint32(2*s.Radius + 1)
		d *= d
		for y := shadow.Min.Y; y < shadow.Max.Y; y++ {
			for x := shadow.Min.X; x < shadow.Max.X; x++ {
				var sum uint32
				for yy := -s.Radius; yy <= s.Radius; yy++ {
					for xx := -s.Radius; xx <= s.Radius; xx++ {
						sum += body.alpha(x-s.Offset.X+xx, y-s.Offset.Y+yy)
					}
				}
				a := (((sum+d/2)/d)*uint32(s.Opacity) + 127) / 255
				out.put(x, y, referenceLayerScale(s.Color|0xff000000, a))
			}
		}
		out.blit(body, image.Point{}, 255, out.bounds)
		return out
	}
	return body
}

func referenceLayerFrame(w, h int, bg uint32, placements []LayerPlacement) []uint32 {
	dst := newLayerOracle(image.Rect(0, 0, w, h))
	for i := range dst.pixels {
		dst.pixels[i] = bg | 0xff000000
	}
	for _, p := range placements {
		if p.Opacity == 0 {
			continue
		}
		clip := dst.bounds
		if p.ClipEnabled {
			clip = clip.Intersect(p.Clip)
		}
		dst.blitPlacement(referenceLayerRender(p.Layer), p, clip)
	}
	return dst.pixels
}

func requireLayer(t testing.TB, w, h int, ops []LayerOperation) *Layer {
	t.Helper()
	l, err := NewLayer(w, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetOperations(ops); err != nil {
		t.Fatal(err)
	}
	return l
}

func layerRectangleMask(w, h int) *StripMask {
	m := &StripMask{Bounds: image.Rect(0, 0, w, h), Strips: make([]Strip, h)}
	for y := range h {
		m.Strips[y] = Strip{int32(y), 0, int32(w), -1}
	}
	return m
}

func layerRoundMask(w, h int, r float64) *StripMask {
	// Four cubic arcs construct the actual antialiased shape in ownraster.
	x, y := float64(w), float64(h)
	q := r * .5522847498307936
	p := Path{}
	p.MoveTo(r, 0)
	p.LineTo(x-r, 0)
	p.CubicTo(x-r+q, 0, x, r-q, x, r)
	p.LineTo(x, y-r)
	p.CubicTo(x, y-r+q, x-r+q, y, x-r, y)
	p.LineTo(r, y)
	p.CubicTo(r-q, y, 0, y-r+q, 0, y-r)
	p.LineTo(0, r)
	p.CubicTo(0, r-q, r-q, 0, r, 0)
	p.Close()
	var ws CoverageWorkspace
	m := &StripMask{}
	ws.Compile(&p, image.Rect(0, 0, w, h), NonZero, m)
	return m
}

func TestRetainedLayerPackedMath(t *testing.T) {
	r := rand.New(rand.NewSource(3184))
	for i := 0; i < 200000; i++ {
		c := r.Uint32()
		a := uint8(r.Uint32())
		if got, want := scaleLayerPixel(c, a), referenceLayerScale(c, uint32(a)); got != want {
			t.Fatalf("scale %08x %d: %08x != %08x", c, a, got, want)
		}
		src := layerPremul(r.Uint32(), uint8(r.Uint32()))
		dst := layerPremul(r.Uint32(), uint8(r.Uint32()))
		if got, want := layerOver(dst, src), referenceLayerOver(dst, src); got != want {
			t.Fatalf("over %08x %08x: %08x != %08x", dst, src, got, want)
		}
	}
}

func TestRetainedLayerSIMDSpans(t *testing.T) {
	rng := rand.New(rand.NewSource(7021))
	for _, mode := range AvailableSIMD() {
		t.Run(mode.String(), func(t *testing.T) {
			for n := 1; n <= 256; n++ {
				original := make([]uint32, n)
				src := make([]uint32, n)
				for i := range original {
					original[i] = layerPremul(rng.Uint32(), uint8(rng.Uint32()))
					src[i] = layerPremul(rng.Uint32(), uint8(rng.Uint32()))
				}
				for _, opacity := range []uint8{1, 73, 128, 254, 255} {
					want, got := slices.Clone(original), slices.Clone(original)
					for i, c := range src {
						want[i] = referenceLayerOver(want[i], referenceLayerScale(c, uint32(opacity)))
					}
					overLayerPixels(got, src, opacity, mode)
					if !slices.Equal(want, got) {
						t.Fatalf("varying %s n=%d opacity=%d", mode, n, opacity)
					}
					c := layerPremul(rng.Uint32(), opacity)
					copy(got, original)
					copy(want, original)
					for i := range want {
						want[i] = referenceLayerOver(want[i], c)
					}
					overLayerUniform(got, c, mode)
					if !slices.Equal(want, got) {
						t.Fatalf("uniform %s n=%d opacity=%d", mode, n, opacity)
					}
				}
			}
		})
	}
}

func TestRetainedLayerOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(61913))
	f := New(83, 67)
	initial := []LayerOperation{
		{Mask: layerRoundMask(22, 18, 4.3), Color: 0xef4263, Opacity: 215},
		{Mask: layerRoundMask(20, 22, 7.1), At: image.Pt(8, 1), Color: 0x263dd0, Opacity: 146},
		{Mask: layerRoundMask(15, 12, 3.2), At: image.Pt(-5, 20), Color: 0xa4e012, Opacity: 255, Clip: image.Rect(1, 3, 13, 27), ClipEnabled: true},
	}
	a := requireLayer(t, 34, 29, initial)
	b := requireLayer(t, 23, 32, initial[:2])
	if err := a.SetShadow(LayerShadow{image.Pt(-3, 4), 5, 0x211dba, 145}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetShadow(LayerShadow{image.Pt(7, -4), 3, 0x198f44, 225}); err != nil {
		t.Fatal(err)
	}
	c := requireLayer(t, 52, 48, []LayerOperation{
		{Mask: layerRoundMask(52, 48, 9), Color: 0xefdfbc, Opacity: 229},
		{Child: LayerPlacement{Layer: a, At: image.Pt(9, -2), Opacity: 130}},
		{Child: LayerPlacement{Layer: b, At: image.Pt(28, 20), Opacity: 240, ClipEnabled: true, Clip: image.Rect(17, 7, 41, 37)}},
		{Child: LayerPlacement{Layer: a, At: image.Pt(-13, 19), Opacity: 150}},
	})
	if err := c.SetShadow(LayerShadow{image.Pt(3, 2), 4, 0x111813, 90}); err != nil {
		t.Fatal(err)
	}
	d := requireLayer(t, 69, 56, []LayerOperation{
		{Child: LayerPlacement{Layer: c, At: image.Pt(4, 6), Opacity: 225}},
		{Child: LayerPlacement{Layer: b, At: image.Pt(33, 0), Opacity: 191}},
	})
	var renderer LayerRenderer
	modes := AvailableSIMD()
	for i := 0; i < 140; i++ {
		renderer.Mode = modes[i%len(modes)]
		// Dynamic paint, nested scrolling, clip, group opacity and shadow changes,
		// including reuse of the same child in several branches.
		if i%4 == 0 {
			if err := a.SetPaint(i%3, rng.Uint32(), uint8(rng.Intn(256))); err != nil {
				t.Fatal(err)
			}
		}
		if i%7 == 0 {
			p := c.ops[1].Child
			p.At = image.Pt(rng.Intn(60)-30, rng.Intn(50)-25)
			p.FractionX, p.FractionY = uint8(rng.Uint32()), uint8(rng.Uint32())
			p.Opacity = uint8(rng.Intn(256))
			if err := c.SetChildPlacement(1, p); err != nil {
				t.Fatal(err)
			}
		}
		if i%13 == 0 {
			shadow := LayerShadow{image.Pt(rng.Intn(9)-4, rng.Intn(9)-4), rng.Intn(7), rng.Uint32(), uint8(rng.Intn(256))}
			if err := b.SetShadow(shadow); err != nil {
				t.Fatal(err)
			}
		}
		if i%19 == 0 {
			b.DropCache()
		}
		p := []LayerPlacement{
			{Layer: d, At: image.Pt(rng.Intn(22)-11, rng.Intn(26)-13), Opacity: uint8(90 + rng.Intn(166))},
			{Layer: a, At: image.Pt(rng.Intn(70)-10, rng.Intn(72)-10), Opacity: uint8(rng.Intn(256)), ClipEnabled: true, Clip: image.Rect(20, 5, 70, 46)},
			{Layer: c, At: image.Pt(-3+i%11, 20-i%17), Opacity: 180, ClipEnabled: true, Clip: image.Rect(3, 18, 45, 66)},
		}
		switch i % 4 {
		case 1:
			p[0].FractionX = uint8(rng.Uint32())
		case 2:
			p[0].FractionY = uint8(rng.Uint32())
		case 3:
			p[0].FractionX, p[0].FractionY = uint8(rng.Uint32()), uint8(rng.Uint32())
		}
		p[2].FractionX = uint8(i % 256)
		bg := rng.Uint32() & 0xffffff
		want := referenceLayerFrame(f.W, f.H, bg, p)
		if _, err := renderer.Render(f, bg, p, true); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(want, f.Pixels) {
			for k, got := range f.Pixels {
				if got != want[k] {
					t.Fatalf("cached frame %d pixel %d: %08x != %08x", i, k, got, want[k])
				}
			}
		}
		if i%8 == 0 {
			if _, err := renderer.Render(f, bg, p, false); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(want, f.Pixels) {
				t.Fatalf("uncached frame %d differs", i)
			}
		}
	}
}

func TestRetainedLayerFractionalMath(t *testing.T) {
	rng := rand.New(rand.NewSource(29314))
	for i := 0; i < 100000; i++ {
		a, b, c, d := rng.Uint32(), rng.Uint32(), rng.Uint32(), rng.Uint32()
		fx, fy := uint8(rng.Uint32()), uint8(rng.Uint32())
		want := referenceLayerBilinear(a, b, c, d, fx, fy)
		x, y := uint64(fx), uint64(fy)
		got := bilerpLayer(a, b, c, d, (256-x)*(256-y), x*(256-y), (256-x)*y, x*y)
		if got != want {
			t.Fatalf("bilinear %08x != %08x (fx=%d fy=%d)", got, want, fx, fy)
		}
		if got, want := lerpLayer(a, b, fx), referenceLayerBilinear(a, b, c, d, fx, 0); got != want {
			t.Fatalf("lerp %08x != %08x", got, want)
		}
	}
}
func TestRetainedLayerSIMDFilter(t *testing.T) {
	rng := rand.New(rand.NewSource(75413))
	for _, mode := range AvailableSIMD() {
		t.Run(mode.String(), func(t *testing.T) {
			for n := 1; n <= 257; n++ {
				row, prev := make([]uint32, n), make([]uint32, n)
				for i := range row {
					row[i] = layerPremul(rng.Uint32(), uint8(rng.Uint32()))
					prev[i] = layerPremul(rng.Uint32(), uint8(rng.Uint32()))
				}
				for k, pair := range [][2]uint8{{73, 0}, {0, 151}, {1, 254}, {254, 1}, {127, 127}, {255, 255}} {
					dst := make([]uint32, n+3)
					for i := range dst {
						dst[i] = layerPremul(rng.Uint32(), uint8(rng.Uint32()))
					}
					want := slices.Clone(dst)
					at := -1 + (k % 3)
					fx, fy := pair[0], pair[1]
					op := uint8(91 + uint32(k)*31)
					x, y := uint64(fx), uint64(fy)
					w0, w1, w2, w3 := (256-x)*(256-y), x*(256-y), (256-x)*y, x*y
					for i := range want {
						pos := at + i
						c := referenceLayerBilinear(layerRowSample(row, pos), layerRowSample(row, pos-1), layerRowSample(prev, pos), layerRowSample(prev, pos-1), fx, fy)
						want[i] = referenceLayerOver(want[i], referenceLayerScale(c, uint32(op)))
					}
					filterLayerSpan(dst, row, prev, at, fx, fy, op, mode, w0, w1, w2, w3)
					if !slices.Equal(want, dst) {
						t.Fatalf("%s n=%d fx=%d fy=%d pos=%d", mode, n, fx, fy, at)
					}
				}
			}
		})
	}
}

func TestRetainedLayerFractionalTranslation(t *testing.T) {
	l := requireLayer(t, 1, 1, []LayerOperation{{Mask: layerRectangleMask(1, 1), Color: 0xff0000, Opacity: 255}})
	f := New(4, 4)
	var r LayerRenderer
	p := LayerPlacement{Layer: l, Opacity: 255}
	var err error
	p, err = p.WithTranslation(-1.25, .75)
	if err != nil || p.At != image.Pt(-2, 0) || p.FractionX != 192 || p.FractionY != 192 {
		t.Fatalf("negative translation %+v %v", p, err)
	}
	if _, err = p.WithTranslation(math.NaN(), 1); err == nil {
		t.Fatal("accepted NaN")
	}
	if _, err = p.WithTranslation(math.Inf(1), 1); err == nil {
		t.Fatal("accepted inf")
	}
	if _, err = p.WithTranslation(layerMaxOffset+1, 1); err == nil {
		t.Fatal("accepted oversized position")
	}
	p, err = p.WithTranslation(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	roots := []LayerPlacement{p}
	s, err := r.Render(f, 0, roots, true)
	if err != nil || s.ResampledPixels != 0 || s.RebuiltLayers != 1 || f.Pixels[5] != 0xffff0000 {
		t.Fatalf("integer path: %v %+v", err, s)
	}
	p, err = p.WithTranslation(1.5, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	roots[0] = p
	s, err = r.Render(f, 0, roots, true)
	if err != nil || s.ResampledPixels != 4 || s.RebuiltLayers != 0 || s.ReusedLayers != 1 {
		t.Fatalf("fractional path: %v %+v", err, s)
	}
	for i, c := range f.Pixels {
		want := uint32(0xff000000)
		if i == 5 || i == 6 || i == 9 || i == 10 {
			want = 0xff400000
		}
		if c != want {
			t.Fatalf("pixel %d: %08x != %08x", i, c, want)
		}
	}
	roots[0].ClipEnabled = true
	roots[0].Clip = image.Rect(2, 0, 4, 4)
	s, err = r.Render(f, 0, roots, true)
	if err != nil || s.ResampledPixels != 2 || s.RebuiltLayers != 0 || f.Pixels[5] != 0xff000000 || f.Pixels[6] != 0xff400000 {
		t.Fatalf("clipped fractional path: %v %+v", err, s)
	}
}
func TestRetainedLayerIsolatedGroup(t *testing.T) {
	l := requireLayer(t, 10, 10, []LayerOperation{
		{Mask: layerRectangleMask(10, 10), Color: 0xff0000, Opacity: 255},
		{Mask: layerRectangleMask(6, 6), At: image.Pt(4, 4), Color: 0x0000ff, Opacity: 255},
	})
	var r LayerRenderer
	f := New(10, 10)
	s, err := r.Render(f, 0, []LayerPlacement{{Layer: l, Opacity: 128}}, true)
	if err != nil {
		t.Fatal(err)
	}
	// The lower red shape must not leak through a fully opaque blue shape
	// within an isolated half-opacity group.
	if f.Pixels[0] != 0xff800000 || f.Pixels[55] != 0xff000080 || s.RebuiltLayers != 1 {
		t.Fatal(f.Pixels[0], f.Pixels[55], s)
	}
}

func TestRetainedLayerInvalidation(t *testing.T) {
	a := requireLayer(t, 8, 8, []LayerOperation{{Mask: layerRectangleMask(8, 8), Opacity: 255, Color: 0xff0000}})
	b := requireLayer(t, 8, 8, []LayerOperation{{Mask: layerRectangleMask(8, 8), Opacity: 255, Color: 0x00ff00}})
	p := LayerPlacement{Layer: a, At: image.Pt(0, 0), Opacity: 255}
	parent := requireLayer(t, 16, 16, []LayerOperation{{Child: p}, {Child: p}})
	var r LayerRenderer
	f := New(40, 32)
	roots := []LayerPlacement{{Layer: b, Opacity: 255}, {Layer: parent, At: image.Pt(4, 4), Opacity: 255}, {Layer: a, At: image.Pt(20, 20), Opacity: 255}}
	check := func(rebuilt, reused int) {
		t.Helper()
		s, err := r.Render(f, 0x161920, roots, true)
		if err != nil {
			t.Fatal(err)
		}
		if s.RebuiltLayers != rebuilt || s.ReusedLayers != reused {
			t.Fatalf("expected rebuild/reuse %d/%d, got %+v", rebuilt, reused, s)
		}
		if !slices.Equal(f.Pixels, referenceLayerFrame(f.W, f.H, 0x161920, roots)) {
			t.Fatal("stale content")
		}
	}
	check(3, 0)
	old := slices.Clone(f.Pixels)
	roots[1].At = image.Pt(11, 4)
	check(0, 3)
	if slices.Equal(old, f.Pixels) {
		t.Fatal("move failed to change output")
	}
	if err := a.SetPaint(0, 0x0000ff, 255); err != nil {
		t.Fatal(err)
	}
	check(2, 1)
	p.At = image.Pt(3, 4)
	if err := parent.SetChildPlacement(0, p); err != nil {
		t.Fatal(err)
	}
	check(1, 2)
	if err := a.SetShadow(LayerShadow{Radius: 2, Color: 0, Offset: image.Pt(2, 2), Opacity: 200}); err != nil {
		t.Fatal(err)
	}
	check(2, 1)
	a.DropCache()
	check(2, 1)
	// Both graph and coverage failures leave the previously accepted content
	// untouched, rather than publishing an incomplete update.
	if err := a.SetOperations([]LayerOperation{{Child: LayerPlacement{Layer: parent, Opacity: 255}}}); err == nil {
		t.Fatal("accepted indirect cycle")
	}
	bad := layerRectangleMask(8, 8)
	bad.Strips[0].Offset = 5
	if err := a.SetOperations([]LayerOperation{{Mask: bad, Opacity: 255}}); err == nil {
		t.Fatal("accepted corrupt mask")
	}
	if err := parent.SetChildPlacement(0, LayerPlacement{Layer: b, Opacity: 255}); err == nil {
		t.Fatal("accepted unexpected child replacement")
	}
	if err := a.SetShadow(LayerShadow{Radius: 129}); err == nil {
		t.Fatal("accepted oversized radius")
	}
	check(0, 3)

	// Explicitly hide both nested placements; changing the still-visible root
	// copy of its child must not invalidate the hidden parent. Revealing the
	// child rebuilds and observes its newest content, not the old snapshot.
	p.Opacity = 0
	for i := range parent.ops {
		if err := parent.SetChildPlacement(i, p); err != nil {
			t.Fatal(err)
		}
	}
	check(1, 2)
	if err := a.SetPaint(0, 0xffaa00, 200); err != nil {
		t.Fatal(err)
	}
	check(1, 2)
	p.Opacity = 255
	if err := parent.SetChildPlacement(0, p); err != nil {
		t.Fatal(err)
	}
	check(1, 2)
}

func TestRetainedLayerOwnsCoverage(t *testing.T) {
	mask := &StripMask{Bounds: image.Rect(0, 0, 2, 1), Strips: []Strip{{0, 0, 2, 0}}, Alpha: []uint8{100, 200}}
	a := requireLayer(t, 2, 1, []LayerOperation{{Mask: mask, Opacity: 255, Color: 0xff0000}})
	var r LayerRenderer
	f := New(2, 1)
	roots := []LayerPlacement{{Layer: a, Opacity: 255}}
	_, err := r.Render(f, 0, roots, true)
	if err != nil {
		t.Fatal(err)
	}
	old := slices.Clone(f.Pixels)
	// Reuse caller scratch storage after SetOperations and force rerasterization.
	mask.Alpha[0] = 0
	mask.Strips[0].Offset = 99
	a.DropCache()
	_, err = r.Render(f, 0, roots, true)
	if err != nil || !slices.Equal(old, f.Pixels) {
		t.Fatalf("cache didn't own immutable coverage: %v", err)
	}
}

func retainedLayerFixture(t testing.TB) ([]*Layer, []LayerPlacement, *Surface) {
	t.Helper()
	const w, h = 1280, 800
	const cardW, cardH = 232, 174
	panel := layerRoundMask(cardW, cardH, 12)
	shape := layerRoundMask(88, 62, 11.5)
	bar := layerRoundMask(140, 10, 5)
	chip := layerRoundMask(65, 24, 8)
	dot := layerRoundMask(14, 14, 7)
	layers := make([]*Layer, 12)
	roots := make([]LayerPlacement, len(layers))
	for i := range layers {
		ops := []LayerOperation{
			{Mask: panel, Opacity: 255, Color: 0xfbfcff},
			{Mask: bar, At: image.Pt(16, 18), Opacity: 255, Color: 0x26324b},
			{Mask: chip, At: image.Pt(151, 16), Opacity: 255, Color: 0xdde5ff},
			{Mask: dot, At: image.Pt(160, 21), Opacity: 255, Color: 0x5874ed},
		}
		// Several semi-transparent overlapping gradients (stacked vector
		// shapes) produce substantial actual per-pixel work when recomposed.
		for j := 0; j < 20; j++ {
			c := uint32((j*9+41)<<16 | (i*4+98)<<8 | 221)
			ops = append(ops, LayerOperation{Mask: shape, At: image.Pt(15+(j*23)%112, 49+(j*17)%56), Color: c, Opacity: uint8(80 + j*5)})
		}
		ops = append(ops,
			LayerOperation{Mask: bar, At: image.Pt(16, 153), Color: 0xa0aec6, Opacity: 190},
			LayerOperation{Mask: dot, At: image.Pt(200, 151), Color: 0x25aa8a, Opacity: 255},
		)
		l := requireLayer(t, cardW, cardH, ops)
		if err := l.SetShadow(LayerShadow{Offset: image.Pt(2, 8), Radius: 10, Color: 0x293954, Opacity: 80}); err != nil {
			t.Fatal(err)
		}
		layers[i] = l
		roots[i] = LayerPlacement{Layer: l, At: image.Pt(56+(i%4)*304, 76+(i/4)*240), Opacity: 255, ClipEnabled: true, Clip: image.Rect(20, 48, w-20, h-28)}
	}
	return layers, roots, New(w, h)
}

func moveRetainedFixture(roots []LayerPlacement, frame int) {
	for i := range roots {
		roots[i].At = image.Pt(56+(i%4)*304+(frame+i)%31-15, 76+(i/4)*240-(frame*3)%120)
		if i%5 == 0 {
			roots[i].Opacity = uint8(170 + (frame*3+i)%86)
		}
	}
}

func selectedLayerSIMD(t testing.TB) SIMDMode {
	t.Helper()
	request := os.Getenv("VOA_LAYER_SIMD")
	for _, mode := range AvailableSIMD() {
		if mode.String() == request {
			return mode
		}
	}
	if request != "" {
		t.Fatalf("unsupported requested SIMD mode %q", request)
	}
	return Scalar
}

func BenchmarkRetainedLayerFrame(b *testing.B) {
	for _, mode := range []struct {
		name          string
		retain, mixed bool
	}{
		{"rebuild-all-scroll", false, false},
		{"cached-scroll", true, false},
		{"rebuild-all-mixed", false, true},
		{"cached-mixed", true, true},
	} {
		b.Run(mode.name, func(b *testing.B) {
			layers, roots, frame := retainedLayerFixture(b)
			r := LayerRenderer{Mode: selectedLayerSIMD(b)}
			if _, err := r.Render(frame, 0xe7ebf3, roots, mode.retain); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			var rebuilt, shape, shadow, comp, copied int64
			for n := 0; n < b.N; n++ {
				moveRetainedFixture(roots, n)
				if mode.mixed {
					if err := layers[n%len(layers)].SetPaint(6, uint32(0x3366aa+(n%50)*0x020000), 212); err != nil {
						b.Fatal(err)
					}
				}
				s, err := r.Render(frame, 0xe7ebf3, roots, mode.retain)
				if err != nil {
					b.Fatal(err)
				}
				rebuilt += int64(s.RebuiltLayers)
				shape += s.ShapePixels
				shadow += s.ShadowPixels
				comp += s.CompositePixels
				copied += s.CopiedPixels
			}
			b.StopTimer()
			b.ReportMetric(float64(rebuilt)/float64(b.N), "layers-rebuilt/frame")
			b.ReportMetric(float64(shape)/float64(b.N), "shape-px/frame")
			b.ReportMetric(float64(shadow)/float64(b.N), "shadow-px/frame")
			b.ReportMetric(float64(comp)/float64(b.N), "composite-px/frame")
			b.ReportMetric(float64(copied)/float64(b.N), "copy-px/frame")
		})
	}
}

func TestRetainedLayerFixtureFrames(t *testing.T) {
	// Pixel-exact cached vs forced recomposition on a changing scene, and
	// optional real fixture PNGs from the output buffer for visual inspection.
	layers, roots, frame := retainedLayerFixture(t)
	layersRef, rootsRef, frameRef := retainedLayerFixture(t)
	modes := AvailableSIMD()
	cached := LayerRenderer{Mode: modes[len(modes)-1]}
	uncached := LayerRenderer{Mode: Scalar}
	prev := make([]uint32, len(frame.Pixels))
	dir := os.Getenv("VOA_LAYER_IMAGES")
	for i := 0; i < 32; i++ {
		moveRetainedFixture(roots, i)
		moveRetainedFixture(rootsRef, i)
		for _, ls := range [][]*Layer{layers, layersRef} {
			if err := ls[i%len(ls)].SetPaint(6, uint32(0x3366aa+i*0x020000), 212); err != nil {
				t.Fatal(err)
			}
		}
		s, err := cached.Render(frame, 0xe7ebf3, roots, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := uncached.Render(frameRef, 0xe7ebf3, rootsRef, false); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(frame.Pixels, frameRef.Pixels) || slices.Equal(frame.Pixels, prev) {
			t.Fatalf("frame %d differs from oracle or was a no-op", i)
		}
		copy(prev, frame.Pixels)
		if i > 0 && s.RebuiltLayers != 1 {
			t.Fatalf("frame %d should rebuild one changed layer, got %+v", i, s)
		}
		if dir != "" && (i == 0 || i == 31) {
			fn := filepath.Join(dir, fmt.Sprintf("layers-scroll-%02d.png", i))
			out, err := os.Create(fn)
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(out, frame.Image())
			closeErr := out.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("PNG: %v %v", err, closeErr)
			}
		}
	}
}

func TestRetainedLayerFractionalFrames(t *testing.T) {
	layers, roots, frame := retainedLayerFixture(t)
	layersRef, rootsRef, frameRef := retainedLayerFixture(t)
	modes := AvailableSIMD()
	cached, uncached := LayerRenderer{Mode: modes[len(modes)-1]}, LayerRenderer{Mode: Scalar}
	var durations []time.Duration
	for i := 0; i < 32; i++ {
		moveRetainedFixture(roots, i)
		moveRetainedFixture(rootsRef, i)
		for j := range roots {
			roots[j].FractionX = uint8((i*17 + j*5) % 256)
			roots[j].FractionY = uint8((i*23 + j*7) % 256)
			rootsRef[j].FractionX, rootsRef[j].FractionY = roots[j].FractionX, roots[j].FractionY
		}
		for _, ls := range [][]*Layer{layers, layersRef} {
			if err := ls[i%len(ls)].SetPaint(6, uint32(0x3366aa+i*0x020000), 212); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		s, err := cached.Render(frame, 0xe7ebf3, roots, true)
		if i > 3 {
			durations = append(durations, time.Since(start))
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := uncached.Render(frameRef, 0xe7ebf3, rootsRef, false); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(frame.Pixels, frameRef.Pixels) {
			t.Fatalf("fractional stale frame %d", i)
		}
		if i > 0 && (s.RebuiltLayers != 1 || s.ResampledPixels == 0) {
			t.Fatalf("fractional reuse frame %d %+v", i, s)
		}
		if dir := os.Getenv("VOA_LAYER_IMAGES"); dir != "" && i == 31 {
			out, err := os.Create(filepath.Join(dir, "layers-fractional.png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(out, frame.Image())
			closeErr := out.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("PNG: %v %v", err, closeErr)
			}
		}
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	t.Logf("fractional mixed mode=%s n=%d median=%v p95=%v (correctness run; not isolated timing)", cached.Mode, len(durations), durations[len(durations)/2], durations[(len(durations)*95+99)/100-1])
}

func TestRetainedLayerInterleavedTiming(t *testing.T) {
	if os.Getenv("VOA_LAYER_TIMING") == "" {
		t.Skip("opt-in timing experiment")
	}
	// Interleave the two paths for the same changing scenes; verify every pixel
	// outside timing. Alternate order deterministically to reduce host bias.
	for _, mixed := range []bool{false, true} {
		layersA, rootsA, frameA := retainedLayerFixture(t)
		layersB, rootsB, frameB := retainedLayerFixture(t)
		mode := selectedLayerSIMD(t)
		cached, uncached := LayerRenderer{Mode: mode}, LayerRenderer{Mode: mode}
		var times [2][]time.Duration
		for i := 0; i < 80; i++ {
			moveRetainedFixture(rootsA, i)
			moveRetainedFixture(rootsB, i)
			if mixed {
				for _, ls := range [][]*Layer{layersA, layersB} {
					if err := ls[i%len(ls)].SetPaint(6, uint32(0x3366aa+(i%50)*0x020000), 212); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, j := range []int{i % 2, (i + 1) % 2} {
				start := time.Now()
				var err error
				if j == 0 {
					_, err = uncached.Render(frameB, 0xe7ebf3, rootsB, false)
				} else {
					_, err = cached.Render(frameA, 0xe7ebf3, rootsA, true)
				}
				elapsed := time.Since(start)
				if err != nil {
					t.Fatal(err)
				}
				if i >= 16 {
					times[j] = append(times[j], elapsed)
				}
			}
			if !slices.Equal(frameA.Pixels, frameB.Pixels) {
				t.Fatal("timed output mismatch")
			}
		}
		for j, values := range times {
			sort.Slice(values, func(a, b int) bool { return values[a] < values[b] })
			t.Logf("mode=%s mixed=%t retained=%t n=%d median=%v p95=%v", mode, mixed, j == 1, len(values), values[len(values)/2], values[(len(values)*95+99)/100-1])
		}
	}
}
