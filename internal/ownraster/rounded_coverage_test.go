package ownraster

import (
	"image"
	"math"
	"testing"
)

func coveragePointInside(b Rect, r float64, tr ShapeTransform, x, y float64) bool {
	sn, cs := math.Sincos(tr.Angle)
	x, y = x-tr.Center.X-tr.X, y-tr.Center.Y-tr.Y
	x, y = tr.Center.X+(x*cs+y*sn)/tr.Scale, tr.Center.Y+(-x*sn+y*cs)/tr.Scale
	if x < b.X || x >= b.X+b.W || y < b.Y || y >= b.Y+b.H {
		return false
	}
	r = max(0, min(r, b.W/2, b.H/2))
	if r == 0 {
		return true
	}
	cx, cy := max(b.X+r, min(x, b.X+b.W-r)), max(b.Y+r, min(y, b.Y+b.H-r))
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}
func supersampleCoverage(b Rect, r float64, tr ShapeTransform, x, y, samples int) float64 {
	// Independent two-dimensional sample oracle, not the scan-interval algorithm.
	n := 0
	for j := 0; j < samples; j++ {
		for i := 0; i < samples; i++ {
			if coveragePointInside(b, r, tr, float64(x)+(float64(i)+.5)/float64(samples), float64(y)+(float64(j)+.5)/float64(samples)) {
				n++
			}
		}
	}
	return float64(n) / float64(samples*samples)
}

func TestRoundedCoverageOracle(t *testing.T) {
	var scratch CoverageScratch
	rect := Rect{X: 5.25, Y: 6.75, W: 18, H: 18}
	clip := image.Rect(0, 0, 36, 34)
	for _, tr := range []ShapeTransform{
		{Scale: 1},
		{Center: Point{X: 14, Y: 16}, X: 2.5, Y: 1.75, Scale: 1.12, Angle: .42},
		{Center: Point{X: 14, Y: 16}, X: -5, Y: -8, Scale: .8, Angle: -.9},
	} {
		for _, r := range []float64{9, 5.7, 1.2, .49, .1, 0} {
			spans := scratch.RoundedCoverage(nil, rect, r, 1, tr, clip)
			outer, inner := make([]uint8, clip.Dx()*clip.Dy()), make([]uint8, clip.Dx()*clip.Dy())
			for _, s := range spans {
				if s.Rect.Intersect(clip) != s.Rect || s.Outer == 0 || s.Inner > s.Outer {
					t.Fatalf("invalid coverage run %+v", s)
				}
				for y := s.Rect.Min.Y; y < s.Rect.Max.Y; y++ {
					for x := s.Rect.Min.X; x < s.Rect.Max.X; x++ {
						i := y*clip.Dx() + x
						if outer[i] != 0 {
							t.Fatalf("overlapping runs at %d,%d", x, y)
						}
						outer[i], inner[i] = s.Outer, s.Inner
					}
				}
			}
			in := Rect{X: rect.X + 1, Y: rect.Y + 1, W: rect.W - 2, H: rect.H - 2}
			maxError := 0.0
			for y := clip.Min.Y; y < clip.Max.Y; y++ {
				for x := clip.Min.X; x < clip.Max.X; x++ {
					i := y*clip.Dx() + x
					o := supersampleCoverage(rect, r, tr, x, y, 32)
					ii := supersampleCoverage(in, max(0, r-1), tr, x, y, 32)
					maxError = max(maxError, math.Abs(float64(outer[i])/255-o), math.Abs(float64(inner[i])/255-ii))
				}
			}
			if maxError > .045 {
				t.Fatalf("radius %.2f transform %+v max coverage error %.5f", r, tr, maxError)
			}
		}
	}
}

func TestRoundedCoverageMonotoneMorph(t *testing.T) {
	var scratch CoverageScratch
	var dst []CoverageRect
	for _, d := range []float64{18, 36, 96} {
		previous := 0.0
		for f := 0; f <= 180; f++ {
			dst = scratch.RoundedCoverage(dst, Rect{X: .25, Y: .25, W: d, H: d}, d/2*(1-float64(f)/180), 0, ShapeTransform{Scale: 1}, image.Rect(-2, -2, int(d)+3, int(d)+3))
			area := 0.0
			for _, span := range dst {
				area += float64(span.Outer) * float64(span.Rect.Dx()*span.Rect.Dy()) / 255
			}
			// Quantized coverage can move by at most rounding around the
			// boundary; a rounded-to-square morph cannot shrink perceptibly.
			if area+.1 < previous {
				t.Fatalf("%.0fpx frame %d lost %.3f square-pixels", d, f, previous-area)
			}
			previous = area
		}
		if math.Abs(previous-d*d) > .9 {
			t.Fatalf("square area %f, want %f", previous, d*d)
		}
	}
}

func TestRoundedCoverageCoalescesLargeOpaqueInterior(t *testing.T) {
	var scratch CoverageScratch
	dst := scratch.RoundedCoverage(nil, Rect{X: 0, Y: 0, W: 3840, H: 2160}, 0, 0, ShapeTransform{Scale: 1}, image.Rect(0, 0, 3840, 2160))
	if len(dst) != 1 || dst[0].Rect != image.Rect(0, 0, 3840, 2160) || dst[0].Outer != 255 {
		t.Fatalf("opaque interior fragmented: %+v", dst)
	}
}
func BenchmarkRoundedCoverage(b *testing.B) {
	var scratch CoverageScratch
	var dst []CoverageRect
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst = scratch.RoundedCoverage(dst, Rect{X: 2.25, Y: 3.25, W: 96, H: 96}, 48*float64(i%181)/180, 1, ShapeTransform{Scale: 1}, image.Rect(0, 0, 120, 120))
	}
}
