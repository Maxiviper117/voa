//go:build linux && cgo

package gpuraster

import (
	"math/rand"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestComputeThreadOwnership(t *testing.T) {
	g := newGPU(t, 19, 17, 64)
	if _, e := g.Render(nil, bg); e != nil {
		t.Fatal(e)
	}
	ch := make(chan error, 1)
	go func() { _, e := g.Render(nil, bg); ch <- e }()
	if <-ch == nil {
		t.Fatal("wrong-thread render accepted")
	}
	if q, e := Open(17, 19, 64); e == nil {
		q.Close()
		t.Fatal("nested context silently replaced owner context")
	}
	if _, e := g.Render(nil, bg); e != nil || g.Texture() == 0 {
		t.Fatal("nested context failure damaged original", e)
	}
}

func TestComputeCompareWorkgroups(t *testing.T) {
	if os.Getenv("VOA_GPU_BENCH") == "" {
		t.Skip("set VOA_GPU_BENCH=1")
	}
	const w, h, n = 320, 180, 36
	cpu, e := ownraster.NewDynamicComposer(w, h, 16, 2, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer cpu.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	for _, variant := range []struct{ name, rowSource, source string }{{"per-pixel", "", scalarRasterSource}, {"cooperative subrows", "", cooperativeRasterSource}, {"compact crossing bins with sample prefix", rowsSource, binnedSampleSource}, {"sorted crossing intervals", rowsSource, rasterSource}} {
		t.Run(variant.name, func(t *testing.T) {
			g, e := openRaster(w, h, 1024, variant.rowSource, variant.source)
			if e != nil {
				t.Fatal(e)
			}
			defer g.Close()
			rng := rand.New(rand.NewSource(20261224))
			var timings []time.Duration
			for i := 0; i < 15; i++ {
				ops := fixture(rng, w, h, n)
				start := time.Now()
				if _, e = g.Render(ops, bg); e != nil {
					t.Fatal(e)
				}
				elapsed := time.Since(start)
				if e = g.Readback(a.Pixels); e != nil {
					t.Fatal(e)
				}
				if e = cpu.RenderCurves(b, ops, bg, ownraster.Scalar); e != nil {
					t.Fatal(e)
				}
				if !slices.Equal(a.Pixels, b.Pixels) {
					t.Fatal("changing scene not exact", i)
				}
				if i >= 3 {
					timings = append(timings, elapsed)
				}
			}
			t.Logf("%s %s, 12 timed warm frames median %s p95 %s (all exact)", variant.name, g.Renderer, median(timings), timings[len(timings)-1])
		})
	}
}
