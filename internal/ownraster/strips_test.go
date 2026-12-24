package ownraster

import (
	"image"
	"math"
	"math/rand"
	"slices"
	"testing"
)

func TestSparseStripsExact(t *testing.T) {
	rng := rand.New(rand.NewSource(777))
	var ws CoverageWorkspace
	var out StripMask
	for i := range 600 {
		var p Path
		p.MoveTo(rng.Float64()*60-15, rng.Float64()*60-15)
		for j := range 6 {
			if j%2 == 0 {
				p.LineTo(rng.Float64()*60-15, rng.Float64()*60-15)
			} else {
				p.QuadTo(rng.Float64()*60-15, rng.Float64()*60-15, rng.Float64()*60-15, rng.Float64()*60-15)
			}
		}
		if i%3 == 0 {
			p.MoveTo(2, 4)
			p.CubicTo(30, -5, -2, 30, 30, 30)
			p.QuadTo(18, 6, 2, 4)
		}
		p.Close()
		b := image.Rect(rng.Intn(16)-10, rng.Intn(16)-10, 35+rng.Intn(20), 35+rng.Intn(20))
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			ref := p.PathMask(b, rule)
			ws.Compile(&p, b, rule, &out)
			if !slices.Equal(ref.Alpha, out.CoverageImage()) {
				t.Fatalf("mask mismatch %d rule %d", i, rule)
			}
			op := uint8(rng.Intn(256))
			c := rng.Uint32() & 0xffffff
			x, y := rng.Intn(40)-15, rng.Intn(40)-15
			clip := image.Rect(3, 2, 40, 39)
			want := New(42, 42)
			want.Clear(0x123456)
			for yy := 0; yy < ref.H; yy++ {
				for xx := 0; xx < ref.W; xx++ {
					px, py := x+xx, y+yy
					if image.Pt(px, py).In(clip) {
						idx := py*want.W + px
						want.Pixels[idx] = slowBlend(want.Pixels[idx], c, uint8(div255(uint32(ref.Alpha[yy*ref.W+xx])*uint32(op))))
					}
				}
			}
			for _, mode := range AvailableSIMD() {
				got := New(42, 42)
				got.Clear(0x123456)
				got.PaintStrips(x, y, &out, c, op, clip, mode)
				if !slices.Equal(got.Pixels, want.Pixels) {
					t.Fatalf("paint mismatch %d %s", i, mode)
				}
			}
		}
	}
	t.Log("1200 exact mask comparisons and clipped source-over paint oracles for every available SIMD mode")
}
func circlePath(cx, cy, r float64) Path {
	var p Path
	k := r * 0.5522847498307936
	p.MoveTo(cx+r, cy)
	p.CubicTo(cx+r, cy+k, cx+k, cy+r, cx, cy+r)
	p.CubicTo(cx-k, cy+r, cx-r, cy+k, cx-r, cy)
	p.CubicTo(cx-r, cy-k, cx-k, cy-r, cx, cy-r)
	p.CubicTo(cx+k, cy-r, cx+r, cy-k, cx+r, cy)
	p.Close()
	return p
}
func TestLargeStripCompression(t *testing.T) {
	p := circlePath(1920, 1080, 960)
	b := image.Rect(0, 0, 3840, 2160)
	var ws CoverageWorkspace
	var m StripMask
	ws.Compile(&p, b, NonZero, &m)
	ref := p.PathMask(b, NonZero)
	if !slices.Equal(ref.Alpha, m.CoverageImage()) {
		t.Fatal("large circle differs")
	}
	t.Logf("4K full target coverage: dense=%d bytes sparse=%d bytes; %.2fx smaller", len(ref.Alpha), m.StorageBytes(), float64(len(ref.Alpha))/float64(m.StorageBytes()))
	if m.StorageBytes() > len(ref.Alpha)/20 {
		t.Fatal("poor interior compression")
	}
	if math.IsNaN(float64(m.StorageBytes())) {
		t.Fatal("invalid")
	}
}
