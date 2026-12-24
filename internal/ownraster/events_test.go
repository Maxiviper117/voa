package ownraster

import (
	"image"
	"math"
	"math/rand"
	"slices"
	"testing"
)

func TestEventCoverageExact(t *testing.T) {
	rng := rand.New(rand.NewSource(921227))
	var ws CoverageWorkspace
	var m StripMask
	// Multiple contours, self-intersections, exact subpixel-boundary values,
	// horizontal edges, negative coordinates, clipping and scratch resizing.
	for i := range 1800 {
		var p Path
		q := func() float64 { return float64(rng.Intn(2048)-512) / 16 }
		for c := 0; c < 1+i%3; c++ {
			p.MoveTo(q(), q())
			for j := range 6 {
				switch j % 3 {
				case 0:
					p.LineTo(q(), q())
				case 1:
					p.QuadTo(q(), q(), q(), q())
				case 2:
					p.CubicTo(q(), q(), q(), q(), q(), q())
				}
			}
			p.Close()
		}
		b := image.Rect(rng.Intn(28)-20, rng.Intn(28)-20, 10+rng.Intn(120), 10+rng.Intn(95))
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			ref := p.PathMask(b, rule)
			ws.CompileEvents(&p, b, rule, &m)
			if !slices.Equal(ref.Alpha, m.CoverageImage()) {
				t.Fatalf("event mask differs iteration=%d rule=%d bounds=%v", i, rule, b)
			}
			ws.CompileBuckets(&p, b, rule, &m)
			if !slices.Equal(ref.Alpha, m.CoverageImage()) {
				t.Fatalf("bucket mask differs iteration=%d rule=%d bounds=%v", i, rule, b)
			}
			for _, mode := range AvailableSIMD() {
				if mode == Scalar {
					continue
				}
				ws.compileBucketsMode(&p, b, rule, &m, mode)
				if !slices.Equal(ref.Alpha, m.CoverageImage()) {
					t.Fatalf("SIMD bucket differs %s scene=%d rule=%d", mode, i, rule)
				}
			}
			// Scratch must be fully clean even after cancellation or clipping.
			for _, v := range ws.eventBits {
				if v != 0 {
					t.Fatal("event bit escaped row")
				}
			}
			for _, v := range ws.eventDelta {
				if v != 0 {
					t.Fatal("event delta escaped row")
				}
			}
		}
	}
	t.Log("3600 exact event masks with clipped/adversarial geometry and reusable scratch")
}

func TestEventCoverageLongInterior(t *testing.T) {
	p := circlePath(1920.25, 1080.125, 960.3)
	b := image.Rect(0, 0, 3840, 2160)
	var ws CoverageWorkspace
	var old, next StripMask
	ws.Compile(&p, b, EvenOdd, &old)
	ws.CompileEvents(&p, b, EvenOdd, &next)
	if !slices.Equal(old.CoverageImage(), next.CoverageImage()) {
		t.Fatal("4K circle event mask differs")
	}
	ws.CompileBuckets(&p, b, EvenOdd, &next)
	if !slices.Equal(old.CoverageImage(), next.CoverageImage()) {
		t.Fatal("4K bucket mask differs")
	}
	if old.StorageBytes() != next.StorageBytes() {
		t.Fatalf("unexpected strip payload change %d vs %d", old.StorageBytes(), next.StorageBytes())
	}
}

func TestBucketAdjacentFloatBoundaries(t *testing.T) {
	var ws CoverageWorkspace
	var out StripMask
	// A negative clip origin makes subtraction lose the tiny distance
	// between adjacent representable floats around the sample center.
	for _, origin := range []int{-1024, -65, 0, 23} {
		for _, direction := range []float64{math.Inf(-1), math.Inf(1)} {
			y := math.Nextafter(23.0625, direction)
			var p Path
			p.MoveTo(1, y)
			p.LineTo(54, y)
			p.LineTo(54, 31.0625)
			p.LineTo(1, 31.0625)
			p.Close()
			b := image.Rect(0, origin, 55, 35)
			ref := p.PathMask(b, NonZero)
			for _, mode := range AvailableSIMD() {
				ws.compileBucketsMode(&p, b, NonZero, &out, mode)
				if !slices.Equal(ref.Alpha, out.CoverageImage()) {
					t.Fatalf("adjacent-float boundary origin=%d direction=%v mode=%s", origin, direction, mode)
				}
			}
		}
	}
}
