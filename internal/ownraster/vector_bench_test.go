package ownraster

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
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

type vectorShape struct {
	path    Path
	bounds  image.Rectangle
	color   uint32
	opacity uint8
	rule    FillRule
}
type denseOp struct {
	m       *Mask
	x, y    int
	c       uint32
	opacity uint8
}

func paintDenseReference(s *Surface, ops []denseOp, bg uint32) {
	s.Clear(bg)
	for _, op := range ops {
		for _, v := range op.m.spans {
			yy := op.y + v.y
			if yy < 0 || yy >= s.H {
				continue
			}
			lo, hi := max(0, op.x+v.lo), min(s.W, op.x+v.hi)
			if lo >= hi {
				continue
			}
			li := v.y*op.m.W + lo - op.x
			BlendCoverage(s.Pixels[yy*s.W+lo:yy*s.W+hi], op.m.Alpha[li:li+hi-lo], op.c, op.opacity, Scalar)
		}
	}
}
func bbox(p Path, w, h int) image.Rectangle {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, e := range p.edges {
		for _, q := range []Point{e.A, e.B} {
			minX = min(minX, q.X)
			minY = min(minY, q.Y)
			maxX = max(maxX, q.X)
			maxY = max(maxY, q.Y)
		}
	}
	return image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(image.Rect(0, 0, w, h))
}
func roundedPath(x, y, w, h, r float64) Path {
	r = min(r, w/2, h/2)
	k := r * .5522847498307936
	var p Path
	p.MoveTo(x+r, y)
	p.LineTo(x+w-r, y)
	p.CubicTo(x+w-r+k, y, x+w, y+r-k, x+w, y+r)
	p.LineTo(x+w, y+h-r)
	p.CubicTo(x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h)
	p.LineTo(x+r, y+h)
	p.CubicTo(x+r-k, y+h, x, y+h-r+k, x, y+h-r)
	p.LineTo(x, y+r)
	p.CubicTo(x, y+r-k, x+r-k, y, x+r, y)
	p.Close()
	return p
}
func vectorFixture(name string, w, h int) []vectorShape {
	rng := rand.New(rand.NewSource(927361))
	colors := []uint32{0x38bdf8, 0xa78bfa, 0x2dd4bf, 0xfb923c, 0xf472b6, 0x60a5fa, 0xe2e8f0, 0x818cf8}
	scale := float64(w) / 1920
	shapes := make([]vectorShape, 0, 12000)
	add := func(p Path, c uint32, opacity uint8, rule FillRule) {
		p.Close()
		b := bbox(p, w, h)
		if !b.Empty() {
			shapes = append(shapes, vectorShape{p, b, c, opacity, rule})
		}
	}
	switch name {
	case "scatter":
		// All 10k markers are actually rendered, not virtualized. Clustered plot
		// with a deterministic subtle opaque grid, variable alpha and mark size.
		for i := 1; i < 12; i++ {
			x := float64(w) * float64(i) / 12
			add(roundedPath(x, 0, max(1, scale), float64(h), 0), 0x263246, 255, NonZero)
		}
		for i := 1; i < 8; i++ {
			y := float64(h) * float64(i) / 8
			add(roundedPath(0, y, float64(w), max(1, scale), 0), 0x263246, 255, NonZero)
		}
		for i := 0; i < 10000; i++ {
			cluster := i % 5
			cx := float64(w) * (.12 + float64(cluster)*.19)
			cy := float64(h) * (.25 + float64((cluster*3)%5)*.12)
			x := cx + rng.NormFloat64()*float64(w)*.08
			y := cy + rng.NormFloat64()*float64(h)*.13
			rad := (2.8 + rng.Float64()*5.4) * scale
			op := uint8(85 + rng.Intn(153))
			if i%7 == 0 {
				op = 255
			}
			add(circlePath(x, y, rad), colors[cluster%len(colors)], op, NonZero)
		}
	case "vector":
		// 750 overlapping organic curves, transparent layers and cut-outs.
		for i := 0; i < 750; i++ {
			x := rng.Float64() * float64(w)
			y := rng.Float64() * float64(h)
			rad := (22 + rng.Float64()*80) * scale
			var p Path
			p.MoveTo(x+rad, y)
			p.CubicTo(x+rad*1.15, y+rad*.8, x-rad*.4, y+rad*1.25, x-rad*.85, y+rad*.2)
			p.CubicTo(x-rad*1.3, y-rad*.95, x+rad*.45, y-rad*1.3, x+rad, y)
			p.Close()
			rule := NonZero
			if i%7 == 0 {
				rule = EvenOdd
				inner := circlePath(x, y, rad*.34)
				p.edges = append(p.edges, inner.edges...)
			}
			op := uint8(125 + rng.Intn(100))
			if i%4 == 0 {
				op = 255
			}
			add(p, colors[i%len(colors)], op, rule)
		}
	case "cards":
		// Opaque stacked dashboard surfaces, rounded panels and translucent overlays.
		for i := 0; i < 48; i++ {
			ww := (600 + rng.Float64()*850) * scale
			hh := (330 + rng.Float64()*550) * scale
			x := rng.Float64()*float64(w) - ww/3
			y := rng.Float64()*float64(h) - hh/3
			add(roundedPath(x+6*scale, y+6*scale, ww, hh, 18*scale), 0x050b13, 160, NonZero)
			add(roundedPath(x, y, ww, hh, 18*scale), uint32(0x112237+i%5*0x030303), 255, NonZero)
			for k := 0; k < 12; k++ {
				bh := (18 + rng.Float64()*75) * scale
				bw := ww / 16
				xx := x + ww*.06 + float64(k)*(ww*.074)
				yy := y + hh*.8 - bh
				add(roundedPath(xx, yy, bw, bh, 4*scale), colors[i%len(colors)], 220, NonZero)
			}
			for k := 0; k < 4; k++ {
				add(roundedPath(x+20*scale, y+(24+float64(k)*18)*scale, ww*(.2+rng.Float64()*.35), 7*scale, 3*scale), 0x94a3b8, 190, NonZero)
			}
		}
	default:
		panic("unknown scene")
	}
	return shapes
}
func encodeFixture(path string, shapes []vectorShape, w, h int) error {
	type vectorJSON struct {
		Edges   []Edge
		Color   uint32
		Opacity uint8
		Rule    FillRule
	}
	items := make([]vectorJSON, 0, len(shapes))
	for _, s := range shapes {
		items = append(items, vectorJSON{s.path.edges, s.color, s.opacity, s.rule})
	}
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(struct {
		Width, Height int
		Shapes        []vectorJSON
	}{w, h, items})
}
func saveVector(t *testing.T, path string, frame *Surface) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, frame.Image()); e != nil {
		t.Fatal(e)
	}
}
func vStats(d []time.Duration) string {
	slices.Sort(d)
	return fmt.Sprintf("%v/%v/%v", d[(len(d)-1)/2], d[(len(d)-1)*95/100], d[(len(d)-1)*99/100])
}
func TestDenseVectorBench(t *testing.T) {
	if os.Getenv("VOA_VECTOR_BENCH") == "" {
		t.Skip("VOA_VECTOR_BENCH=1")
	}
	width, _ := strconv.Atoi(os.Getenv("VOA_VECTOR_WIDTH"))
	if width <= 0 {
		width = 1920
	}
	height := width * 9 / 16
	frames, _ := strconv.Atoi(os.Getenv("VOA_VECTOR_FRAMES"))
	if frames <= 0 {
		frames = 30
	}
	maxWorkers, _ := strconv.Atoi(os.Getenv("VOA_VECTOR_WORKERS"))
	if maxWorkers <= 0 {
		maxWorkers = 4
	}
	sceneName := os.Getenv("VOA_VECTOR_SCENE")
	if sceneName == "" {
		sceneName = "scatter"
	}
	const bg = 0x101827
	shapes := vectorFixture(sceneName, width, height)
	var ws CoverageWorkspace
	ops := make([]DrawOp, 0, len(shapes))
	dense := make([]denseOp, 0, len(shapes))
	retainedBytes, denseBytes := 0, 0
	began := time.Now()
	for _, s := range shapes {
		m := s.path.PathMask(s.bounds, s.rule)
		dense = append(dense, denseOp{m, s.bounds.Min.X, s.bounds.Min.Y, s.color, s.opacity})
		denseBytes += len(m.Alpha) + len(m.spans)*24
	}
	denseCompile := time.Since(began)
	began = time.Now()
	for _, s := range shapes {
		m := &StripMask{}
		ws.Compile(&s.path, s.bounds, s.rule, m)
		ops = append(ops, DrawOp{m, s.bounds.Min.X, s.bounds.Min.Y, s.color, s.opacity})
		retainedBytes += m.StorageBytes()
	}
	sparseCompile := time.Since(began)
	t.Logf("scene=%s %dx%d actual paths=%d dense mask payload=%d sparse payload=%d full compile dense=%v sparse=%v", sceneName, width, height, len(shapes), denseBytes, retainedBytes, denseCompile, sparseCompile)
	reference := New(width, height)
	paintDenseReference(reference, dense, bg)
	dir := os.Getenv("VOA_VECTOR_DIR")
	if dir != "" {
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		saveVector(t, filepath.Join(dir, fmt.Sprintf("%s-%d.png", sceneName, width)), reference)
		if os.Getenv("VOA_VECTOR_EXPORT") == "1" {
			if e := encodeFixture(filepath.Join(dir, fmt.Sprintf("%s-%d.json", sceneName, width)), shapes, width, height); e != nil {
				t.Fatal(e)
			}
		}
	}
	f, display := New(width, height), New(width, height)
	measure := func(label string, render func() error) {
		for range 4 {
			if e := render(); e != nil {
				t.Fatal(e)
			}
			copy(display.Pixels, f.Pixels)
		}
		if !slices.Equal(display.Pixels, reference.Pixels) {
			t.Fatalf("scene %s %s output differs", sceneName, label)
		}
		d := make([]time.Duration, 0, frames)
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		for range frames {
			start := time.Now()
			if e := render(); e != nil {
				t.Fatal(e)
			}
			copy(display.Pixels, f.Pixels)
			d = append(d, time.Since(start))
		}
		runtime.ReadMemStats(&after)
		t.Logf("%s p50/p95/p99=%s allocs/frame=%.3f B/frame=%.2f", label, vStats(d), float64(after.Mallocs-before.Mallocs)/float64(frames), float64(after.TotalAlloc-before.TotalAlloc)/float64(frames))
		runtime.KeepAlive(display)
	}
	if os.Getenv("VOA_VECTOR_SKIP_DENSE") != "1" && os.Getenv("VOA_VECTOR_TILE_ONLY") != "1" {
		measure("dense scalar", func() error { paintDenseReference(f, dense, bg); return nil })
	}
	best := Scalar
	modes := AvailableSIMD()
	if len(modes) > 1 {
		best = modes[len(modes)-1]
	}
	if os.Getenv("VOA_VECTOR_TILE_ONLY") != "1" {
		for _, m := range modes {
			r, e := NewComposer(width, height, 1, ops, false)
			if e != nil {
				t.Fatal(e)
			}
			measure("sparse "+m.String()+" workers=1", func() error { return r.Render(f, bg, m) })
			r.Close()
		}
		for _, workers := range []int{2, maxWorkers} {
			if workers < 2 {
				continue
			}
			r, e := NewComposer(width, height, workers, ops, false)
			if e != nil {
				t.Fatal(e)
			}
			a, b := r.CoverageWork()
			t.Logf("workers=%d coverage contributions=%d/%d", workers, a, b)
			measure("sparse "+best.String()+" workers="+strconv.Itoa(workers), func() error { return r.Render(f, bg, best) })
			r.Close()
		}
		for _, workers := range []int{1, maxWorkers} {
			start := time.Now()
			r, e := NewComposer(width, height, workers, ops, true)
			if e != nil {
				t.Fatal(e)
			}
			a, b := r.CoverageWork()
			t.Logf("cull workers=%d surviving=%d/%d compile=%v", workers, a, b, time.Since(start))
			measure("culled "+best.String()+" workers="+strconv.Itoa(workers), func() error { return r.Render(f, bg, best) })
			r.Close()
		}
	}
	for _, size := range []int{64, 128} {
		for _, cull := range []bool{false, true} {
			start := time.Now()
			r, e := NewTileComposer(width, height, size, maxWorkers, ops, cull)
			if e != nil {
				t.Fatal(e)
			}
			a, b, spans := r.Work()
			t.Logf("tile=%d cull=%v contribution=%d/%d spans=%d compile=%v", size, cull, a, b, spans, time.Since(start))
			measure(fmt.Sprintf("tile=%d cull=%v %s workers=%d", size, cull, best.String(), maxWorkers), func() error { return r.Render(f, bg, best) })
			r.Close()
		}
	}
}
func TestDynamicCoverageBench(t *testing.T) {
	if os.Getenv("VOA_VECTOR_DYNAMIC") == "" {
		t.Skip("VOA_VECTOR_DYNAMIC=1")
	}
	const w, h = 1920, 1080
	const bg = 0x101827
	shapes := vectorFixture("vector", w, h)[:180]
	// Cold per-frame shape coverage after genuine fractional translation;
	// both implementations evaluate the identical flattened geometry.
	var ws CoverageWorkspace
	var mask StripMask
	f, ref := New(w, h), New(w, h)
	shifted := make([]vectorShape, len(shapes))
	for i, s := range shapes {
		shifted[i] = s
		shifted[i].path.edges = make([]Edge, len(s.path.edges))
	}
	move := func(i int) {
		dx, dy := float64(i%13)*.173, float64(i%17)*.117
		for j, s := range shapes {
			for k, e := range s.path.edges {
				shifted[j].path.edges[k] = Edge{Point{e.A.X + dx, e.A.Y + dy}, Point{e.B.X + dx, e.B.Y + dy}}
			}
			shifted[j].bounds = bbox(shifted[j].path, w, h)
		}
	}
	modes := AvailableSIMD()
	best := modes[len(modes)-1]
	render := func(s *Surface, fast bool) {
		s.Clear(bg)
		for _, v := range shifted {
			if fast {
				ws.Compile(&v.path, v.bounds, v.rule, &mask)
				s.PaintStrips(v.bounds.Min.X, v.bounds.Min.Y, &mask, v.color, v.opacity, image.Rect(0, 0, w, h), best)
			} else {
				m := v.path.PathMask(v.bounds, v.rule)
				paintMaskDense(s, denseOp{m, v.bounds.Min.X, v.bounds.Min.Y, v.color, v.opacity})
			}
		}
	}
	for i := range 8 {
		move(i)
		render(ref, false)
		render(f, true)
		if !slices.Equal(f.Pixels, ref.Pixels) {
			t.Fatal("dynamic mismatch", i)
		}
	}
	for _, fast := range []bool{false, true} {
		var before, after runtime.MemStats
		samples := make([]time.Duration, 0, 30)
		runtime.GC()
		runtime.ReadMemStats(&before)
		for i := range 30 {
			start := time.Now()
			move(i + 13)
			render(f, fast)
			samples = append(samples, time.Since(start))
		}
		runtime.ReadMemStats(&after)
		t.Logf("cold fractional moving paths=%d sparse=%v SIMD=%s p50/p95/p99=%s allocated/frame=%d bytes, %d allocs", len(shapes), fast, best, vStats(samples), (after.TotalAlloc-before.TotalAlloc)/30, (after.Mallocs-before.Mallocs)/30)
	}
}
func paintMaskDense(s *Surface, op denseOp) {
	for _, v := range op.m.spans {
		yy := op.y + v.y
		if yy < 0 || yy >= s.H {
			continue
		}
		lo, hi := max(0, op.x+v.lo), min(s.W, op.x+v.hi)
		if lo >= hi {
			continue
		}
		li := v.y*op.m.W + lo - op.x
		BlendCoverage(s.Pixels[yy*s.W+lo:yy*s.W+hi], op.m.Alpha[li:li+hi-lo], op.c, op.opacity, Scalar)
	}
}
