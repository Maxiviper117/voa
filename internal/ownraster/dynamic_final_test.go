package ownraster

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestParallelCurvesExact(t *testing.T) {
	const w, h = 411, 233
	s := newChangingFixture(w, h, 65, "curves")
	ref, target := New(w, h), New(w, h)
	for _, strategy := range []DynamicStrategy{DynamicStaged, DynamicFused, DynamicTiled, DynamicTiledCull} {
		for _, kernel := range []CoverageKernel{CoverageRows, CoverageEvents, CoverageBuckets, CoverageSIMDBuckets} {
			c, e := NewDynamicComposer(w, h, 32, 4, strategy, kernel)
			if e != nil {
				t.Fatal(e)
			}
			for frame := range 12 {
				s.change(frame * 11)
				renderDynamicDense(ref, s.ops)
				for _, mode := range AvailableSIMD() {
					if e := c.RenderCurves(target, s.curves, dynamicBg, mode); e != nil {
						t.Fatal(e)
					}
					if !slices.Equal(ref.Pixels, target.Pixels) {
						t.Fatalf("curve mismatch strategy=%d kernel=%d frame=%d mode=%s", strategy, kernel, frame, mode)
					}
				}
			}
			// Different subsequent frame sizes, empty paths, invalid input,
			// and repeated close must not leak old geometry.
			if e := c.RenderCurves(target, nil, dynamicBg, Scalar); e != nil {
				t.Fatal(e)
			}
			ref.Clear(dynamicBg)
			if !slices.Equal(ref.Pixels, target.Pixels) {
				t.Fatal("stale empty frame")
			}
			err := c.RenderCurves(target, []CurveDraw{{Commands: []CurveCommand{{Verb: CurveMove, A: Point{math.NaN(), 0}}}}}, dynamicBg, Scalar)
			if err == nil {
				t.Fatal("nonfinite coordinates accepted")
			}
			c.Close()
			if e := c.RenderCurves(target, s.curves, dynamicBg, Scalar); e == nil {
				t.Fatal("closed compositor accepted curves")
			}
		}
	}
	t.Log("all parallel flattening strategies: all scene frames per SIMD mode match dense oracle")
}

type rapidVariant struct {
	name        string
	draw        func(int)
	prepare     func(int)
	close       func()
	total, prep []time.Duration
}

func TestRapidFinalBench(t *testing.T) {
	if os.Getenv("VOA_RAPID_FINAL") == "" {
		t.Skip("VOA_RAPID_FINAL=1")
	}
	w, _ := strconv.Atoi(os.Getenv("VOA_RAPID_WIDTH"))
	if w == 0 {
		w = 1920
	}
	h := w * 9 / 16
	n, _ := strconv.Atoi(os.Getenv("VOA_RAPID_PATHS"))
	if n == 0 {
		n = 180
	}
	count, _ := strconv.Atoi(os.Getenv("VOA_RAPID_FRAMES"))
	if count == 0 {
		count = 60
	}
	workers, _ := strconv.Atoi(os.Getenv("VOA_RAPID_WORKERS"))
	if workers == 0 {
		workers = 4
	}
	kind := os.Getenv("VOA_RAPID_KIND")
	if kind == "" {
		kind = "curves"
	}
	modes := AvailableSIMD()
	mode := modes[len(modes)-1]
	if req := os.Getenv("VOA_RAPID_MODE"); req != "" {
		found := false
		for _, m := range modes {
			if m.String() == req {
				mode = m
				found = true
				break
			}
		}
		if !found {
			t.Fatal("unavailable SIMD", req)
		}
	}
	scene := newChangingFixture(w, h, n, kind)
	target, reference := New(w, h), New(w, h)
	clip := image.Rect(0, 0, w, h)
	var ws CoverageWorkspace
	var mask StripMask
	baseline := func(_ int) {
		target.Clear(dynamicBg)
		for _, v := range scene.ops {
			ws.Compile(&v.Path, v.Bounds, v.Rule, &mask)
			target.PaintStrips(v.Bounds.Min.X, v.Bounds.Min.Y, &mask, v.Color, v.Opacity, clip, mode)
		}
	}
	variants := []rapidVariant{{name: "previous-sequential", draw: baseline, prepare: scene.change, close: func() {}}}
	add := func(name string, k CoverageKernel, strategy DynamicStrategy, bandRows int, parallelCurves bool) {
		c, e := NewDynamicComposer(w, h, bandRows, workers, strategy, k)
		if e != nil {
			t.Fatal(e)
		}
		v := rapidVariant{name: name, close: c.Close, prepare: scene.change}
		if parallelCurves {
			v.prepare = scene.changeCommands
			v.draw = func(_ int) {
				if e := c.RenderCurves(target, scene.curves, dynamicBg, mode); e != nil {
					panic(e)
				}
			}
		} else {
			v.draw = func(_ int) {
				if e := c.Render(target, scene.ops, dynamicBg, mode); e != nil {
					panic(e)
				}
			}
		}
		variants = append(variants, v)
	}
	add("parallel-old", CoverageRows, DynamicStaged, 64, false)
	add("parallel-buckets", CoverageBuckets, DynamicStaged, 64, false)
	add("parallel-simd", CoverageSIMDBuckets, DynamicStaged, 64, false)
	add("fused-simd", CoverageSIMDBuckets, DynamicFused, 64, false)
	if os.Getenv("VOA_RAPID_TILES") == "1" {
		add("tiled-simd", CoverageSIMDBuckets, DynamicTiled, 128, false)
		add("tiled-cull-simd", CoverageSIMDBuckets, DynamicTiledCull, 128, false)
		add("tiled-cull-64", CoverageSIMDBuckets, DynamicTiledCull, 64, false)
	}
	if kind == "curves" {
		add("parallel-curve-simd", CoverageSIMDBuckets, DynamicStaged, 64, true)
		add("fused-curve-simd", CoverageSIMDBuckets, DynamicFused, 64, true)
	}
	if os.Getenv("VOA_RAPID_TILE_COMPARE") == "1" {
		for _, v := range variants {
			v.close()
		}
		variants = nil
		parallel := kind == "curves"
		add("staged", CoverageSIMDBuckets, DynamicStaged, 64, parallel)
		add("fused", CoverageSIMDBuckets, DynamicFused, 64, parallel)
		add("tiled-128", CoverageSIMDBuckets, DynamicTiled, 128, parallel)
		add("tiled-cull-128", CoverageSIMDBuckets, DynamicTiledCull, 128, parallel)
		add("tiled-cull-64", CoverageSIMDBuckets, DynamicTiledCull, 64, parallel)
	}
	defer func() {
		for _, v := range variants {
			v.close()
		}
	}()
	for i := range variants {
		variants[i].total = make([]time.Duration, 0, count)
		variants[i].prep = make([]time.Duration, 0, count)
	}
	// Warm the complete varying-path workload, not only a single frame.
	// Each timed frame still regenerates and rasterizes all geometry.
	for frame := range 24 {
		for _, v := range variants {
			v.prepare(frame)
			v.draw(frame)
		}
	}
	rng := rand.New(rand.NewSource(1234))
	order := make([]int, len(variants))
	for i := range order {
		order[i] = i
	}
	t.Logf("scene=%s %dx%d paths=%d mode=%s workers=%d GOMAXPROCS=%d; %d interleaved frames; all output verified", kind, w, h, n, mode, workers, runtime.GOMAXPROCS(0), count)
	dir := os.Getenv("VOA_RAPID_DIR")
	if dir != "" {
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
	}
	for k := range count {
		frame := k + 47
		// Random interleaving balances shared-host contention between variants.
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for j, i := range order {
			v := &variants[i]
			start := time.Now()
			v.prepare(frame)
			v.prep = append(v.prep, time.Since(start))
			v.draw(frame)
			v.total = append(v.total, time.Since(start))
			if j == 0 {
				copy(reference.Pixels, target.Pixels)
			} else if !slices.Equal(reference.Pixels, target.Pixels) {
				t.Fatalf("timed frame %d differs: %s", frame, v.name)
			}
		}
		// Independent dense reference on a subset, outside timings.
		if k%15 == 0 || k == count-1 {
			scene.change(frame)
			renderDynamicDense(target, scene.ops)
			if !slices.Equal(reference.Pixels, target.Pixels) {
				t.Fatalf("dense oracle failed frame=%d", frame)
			}
			if dir != "" && k == count-1 {
				saveVector(t, filepath.Join(dir, "final-"+kind+"-"+strconv.Itoa(w)+"-"+strconv.Itoa(n)+".png"), target)
			}
		}
	}
	for _, v := range variants {
		t.Logf("%s total p50/p95/p99=%s prepare=%s", v.name, vStats(v.total), vStats(v.prep))
	}
	// Export a short native command fixture for independent native surface proof.
	if kind == "curves" && dir != "" && w == 1920 && n == 180 {
		samples := make([][]CurveDraw, 8)
		for frame := range samples {
			scene.changeCommands(frame*7 + 100)
			samples[frame] = make([]CurveDraw, n)
			for i, v := range scene.curves {
				samples[frame][i] = v
				samples[frame][i].Commands = slices.Clone(v.Commands)
			}
		}
		file, e := os.Create(filepath.Join(dir, "native-curves.json"))
		if e != nil {
			t.Fatal(e)
		}
		e = json.NewEncoder(file).Encode(struct {
			Width, Height int
			Frames        [][]CurveDraw
		}{w, h, samples})
		file.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
}

func TestRapidVideo(t *testing.T) {
	dir := os.Getenv("VOA_RAPID_VIDEO")
	if dir == "" {
		t.Skip("VOA_RAPID_VIDEO=directory")
	}
	const w, h = 960, 540
	scene := newChangingFixture(w, h, 180, "curves")
	target := New(w, h)
	composer, e := NewDynamicComposer(w, h, 64, 4, DynamicStaged, CoverageSIMDBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer composer.Close()
	modes := AvailableSIMD()
	mode := modes[len(modes)-1]
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for frame := range 120 {
		scene.changeCommands(frame)
		if e := composer.RenderCurves(target, scene.curves, dynamicBg, mode); e != nil {
			t.Fatal(e)
		}
		name := filepath.Join(dir, "frame-"+fmt.Sprintf("%04d", frame)+".png")
		saveVector(t, name, target)
	}
}

func TestRapidSteadyAlloc(t *testing.T) {
	if os.Getenv("VOA_RAPID_ALLOC") == "" {
		t.Skip("VOA_RAPID_ALLOC=1")
	}
	const w, h, n, frames = 1920, 1080, 180, 120
	fixture := newChangingFixture(w, h, n, "curves")
	target := New(w, h)
	modes := AvailableSIMD()
	mode := modes[len(modes)-1]
	for _, strategy := range []DynamicStrategy{DynamicStaged, DynamicFused, DynamicTiled} {
		c, e := NewDynamicComposer(w, h, 64, 4, strategy, CoverageSIMDBuckets)
		if e != nil {
			t.Fatal(e)
		}
		render := func(frame int) {
			fixture.changeCommands(frame)
			if e := c.RenderCurves(target, fixture.curves, dynamicBg, mode); e != nil {
				panic(e)
			}
		}
		for i := range frames * 2 {
			render(i % frames)
		}
		var before, after runtime.MemStats
		times := make([]time.Duration, frames)
		runtime.GC()
		runtime.ReadMemStats(&before)
		for i := range times {
			start := time.Now()
			render(i)
			times[i] = time.Since(start)
		}
		runtime.ReadMemStats(&after)
		t.Logf("strategy=%d %d warmed changing frames; p50/p95/p99=%s Go heap bytes/frame=%.2f allocs/frame=%.3f", strategy, frames, vStats(times), float64(after.TotalAlloc-before.TotalAlloc)/frames, float64(after.Mallocs-before.Mallocs)/frames)
		c.Close()
	}
}
