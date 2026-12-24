package ownraster

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
)

type changingFixture struct {
	curves []CurveDraw
	w, h   int
	shapes []vectorShape
	ops    []GeometryDraw
	kind   string
}

func newChangingFixture(w, h, n int, kind string) *changingFixture {
	shapes := vectorFixture("vector", w, h)[:n]
	f := &changingFixture{w: w, h: h, shapes: shapes, ops: make([]GeometryDraw, n), kind: kind, curves: make([]CurveDraw, n)}
	for i, s := range shapes {
		f.ops[i] = GeometryDraw{Path: s.path, Bounds: s.bounds, Rule: s.rule, Color: s.color, Opacity: s.opacity}
		f.ops[i].Path.edges = make([]Edge, len(s.path.edges))
		f.curves[i] = CurveDraw{Commands: make([]CurveCommand, 0, 10), Rule: s.rule, Color: s.color, Opacity: s.opacity}
	}
	return f
}

func (f *changingFixture) change(frame int) {
	dx, dy := float64(frame%13)*.173, float64(frame%17)*.117
	for j, s := range f.shapes {
		op := &f.ops[j]
		switch f.kind {
		case "translate":
			for k, e := range s.path.edges {
				op.Path.edges[k] = Edge{Point{e.A.X + dx, e.A.Y + dy}, Point{e.B.X + dx, e.B.Y + dy}}
			}
		case "deform":
			// Each path moves, rotates, scales and shears independently; no
			// integer translation or reusable masks. Every point is transformed
			// from the original geometry, preserving exact contour connectivity.
			t := float64(frame)*.037 + float64(j)*.113
			sn, cs := math.Sincos(t)
			angle := sn * .31
			sa, ca := math.Sincos(angle)
			scale := 1 + cs*.22
			cx, cy := float64(s.bounds.Min.X+s.bounds.Max.X)*.5, float64(s.bounds.Min.Y+s.bounds.Max.Y)*.5
			tx, ty := sn*18+dx, cs*12+dy
			warp := .0011 * sn
			transform := func(p Point) Point {
				x, y := p.X-cx, p.Y-cy
				return Point{cx + scale*(x*ca-y*sa) + tx + warp*y*y, cy + scale*(x*sa+y*ca) + ty}
			}
			for k, e := range s.path.edges {
				op.Path.edges[k] = Edge{transform(e.A), transform(e.B)}
			}
		case "curves":
			f.makeCommands(j, frame)
			flattenCommands(&op.Path, f.curves[j].Commands)
		default:
			panic("unknown changing geometry fixture")
		}
		op.Bounds = bbox(op.Path, f.w, f.h)
	}
}

func (f *changingFixture) makeCommands(j, frame int) {
	s := f.shapes[j]
	t := float64(frame)*.065 + float64(j)*.31
	sn, cs := math.Sincos(t)
	cx, cy := float64(s.bounds.Min.X+s.bounds.Max.X)*.5+sn*12, float64(s.bounds.Min.Y+s.bounds.Max.Y)*.5+cs*9
	r := float64(max(4, max(s.bounds.Dx(), s.bounds.Dy()))) * .46
	rx, ry := r*(1+sn*.25), r*(.8+cs*.25)
	d := &f.curves[j]
	p := d.Commands[:0]
	move := func(x, y float64) { p = append(p, CurveCommand{Verb: CurveMove, A: Point{x, y}}) }
	cubic := func(ax, ay, bx, by, cx, cy float64) {
		p = append(p, CurveCommand{CurveCubic, Point{ax, ay}, Point{bx, by}, Point{cx, cy}})
	}
	closePath := func() { p = append(p, CurveCommand{Verb: CurveClose}) }
	move(cx+rx, cy)
	cubic(cx+rx*(1.15+cs*.18), cy+ry*.8, cx-rx*.4, cy+ry*(1.25+sn*.25), cx-rx*.85, cy+ry*.2)
	cubic(cx-rx*(1.3+sn*.25), cy-ry*.95, cx+rx*.45, cy-ry*(1.3+cs*.23), cx+rx, cy)
	closePath()
	if s.rule == EvenOdd {
		k := .5522847498307936
		ix, iy := rx*.34, ry*.34
		move(cx+ix, cy)
		cubic(cx+ix, cy+iy*k, cx+ix*k, cy+iy, cx, cy+iy)
		cubic(cx-ix*k, cy+iy, cx-ix, cy+iy*k, cx-ix, cy)
		cubic(cx-ix, cy-iy*k, cx-ix*k, cy-iy, cx, cy-iy)
		cubic(cx+ix*k, cy-iy, cx+ix, cy-iy*k, cx+ix, cy)
		closePath()
	}
	d.Commands = p
}
func (f *changingFixture) changeCommands(frame int) {
	for j := range f.shapes {
		f.makeCommands(j, frame)
	}
}

const dynamicBg = 0x101827

func renderDynamicDense(f *Surface, ops []GeometryDraw) {
	f.Clear(dynamicBg)
	for _, v := range ops {
		m := v.Path.PathMask(v.Bounds, v.Rule)
		paintMaskDense(f, denseOp{m, v.Bounds.Min.X, v.Bounds.Min.Y, v.Color, v.Opacity})
	}
}

func TestDynamicComposerExact(t *testing.T) {
	const w, h = 337, 193
	for _, kind := range []string{"translate", "deform", "curves"} {
		f := newChangingFixture(w, h, 40, kind)
		ref, target := New(w, h), New(w, h)
		var rs []*DynamicComposer
		for _, strategy := range []DynamicStrategy{DynamicStaged, DynamicFused, DynamicTiled, DynamicTiledCull} {
			for _, workers := range []int{1, 3, 8} {
				for _, kernel := range []CoverageKernel{CoverageRows, CoverageEvents, CoverageBuckets, CoverageSIMDBuckets} {
					c, e := NewDynamicComposer(w, h, 23, workers, strategy, kernel)
					if e != nil {
						t.Fatal(e)
					}
					rs = append(rs, c)
				}
			}
		}
		for frame := range 9 {
			f.change(frame * 7)
			renderDynamicDense(ref, f.ops)
			for i, r := range rs {
				for _, mode := range AvailableSIMD() {
					if e := r.Render(target, f.ops, dynamicBg, mode); e != nil {
						t.Fatal(e)
					}
					if !slices.Equal(target.Pixels, ref.Pixels) {
						t.Fatalf("different %s scene frame %d composer %d %s", kind, frame, i, mode)
					}
				}
			}
		}
		for _, r := range rs {
			r.Close()
			r.Close()
			if e := r.Render(target, f.ops, dynamicBg, Scalar); e == nil {
				t.Fatal("closed composer accepted frame")
			}
		}
	}
	t.Log("all strategies, worker counts, SIMD modes and changing-scene types matched dense pixels")
}

func TestRapidGeometryBench(t *testing.T) {
	if os.Getenv("VOA_RAPID_BENCH") == "" {
		t.Skip("VOA_RAPID_BENCH=1")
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
		count = 30
	}
	kind := os.Getenv("VOA_RAPID_KIND")
	if kind == "" {
		kind = "translate"
	}
	scene := newChangingFixture(w, h, n, kind)
	f, ref := New(w, h), New(w, h)
	modes := AvailableSIMD()
	best := modes[len(modes)-1]
	maxWorkers := runtime.GOMAXPROCS(0)
	if req := os.Getenv("VOA_RAPID_MODE"); req != "" {
		found := false
		for _, mode := range modes {
			if mode.String() == req {
				best = mode
				found = true
				break
			}
		}
		if !found {
			t.Fatal("requested SIMD unavailable", req)
		}
	}
	var ws CoverageWorkspace
	var m StripMask
	seq := func(kernel CoverageKernel) func() {
		return func() {
			f.Clear(dynamicBg)
			for _, op := range scene.ops {
				switch kernel {
				case CoverageSIMDBuckets:
					ws.compileBucketsMode(&op.Path, op.Bounds, op.Rule, &m, best)
				case CoverageBuckets:
					ws.CompileBuckets(&op.Path, op.Bounds, op.Rule, &m)
				case CoverageEvents:
					ws.CompileEvents(&op.Path, op.Bounds, op.Rule, &m)
				default:
					ws.Compile(&op.Path, op.Bounds, op.Rule, &m)
				}
				f.PaintStrips(m.Bounds.Min.X, m.Bounds.Min.Y, &m, op.Color, op.Opacity, image.Rect(0, 0, w, h), best)
			}
		}
	}
	type variant struct {
		name   string
		render func()
		close  func()
	}
	variants := []variant{
		{"sequential-old", seq(CoverageRows), func() {}},
		{"sequential-events", seq(CoverageEvents), func() {}},
		{"sequential-buckets", seq(CoverageBuckets), func() {}},
	}
	for _, workers := range []int{min(4, maxWorkers), maxWorkers} {
		for _, strategy := range []DynamicStrategy{DynamicStaged, DynamicFused} {
			for _, kernel := range []CoverageKernel{CoverageRows, CoverageEvents, CoverageBuckets, CoverageSIMDBuckets} {
				for _, bandRows := range []int{32, 64, 128} {
					if strategy == DynamicStaged && bandRows != 64 {
						continue
					}
					if os.Getenv("VOA_RAPID_FOCUS") == "bucket" && (kernel != CoverageBuckets && kernel != CoverageSIMDBuckets && (strategy != DynamicStaged || bandRows != 64)) {
						continue
					}
					c, e := NewDynamicComposer(w, h, bandRows, workers, strategy, kernel)
					if e != nil {
						t.Fatal(e)
					}
					name := fmt.Sprintf("strategy=%d kernel=%d workers=%d band=%d", strategy, kernel, workers, bandRows)
					variants = append(variants, variant{name, func() {
						if e := c.Render(f, scene.ops, dynamicBg, best); e != nil {
							panic(e)
						}
					}, c.Close})
				}
			}
		}
		if workers == maxWorkers {
			break
		}
	}
	defer func() {
		for _, v := range variants {
			v.close()
		}
	}()
	scene.change(5)
	renderDynamicDense(ref, scene.ops)
	t.Logf("scene=%s %dx%d paths=%d mode=%s cpus=%d; complete transform/flatten+coverage+paint", kind, w, h, n, best, maxWorkers)
	dir := os.Getenv("VOA_RAPID_DIR")
	if dir != "" {
		os.MkdirAll(dir, 0755)
		saveVector(t, filepath.Join(dir, fmt.Sprintf("%s-%d-%d.png", kind, w, n)), ref)
	}
	for _, v := range variants {
		v.render()
		if !slices.Equal(f.Pixels, ref.Pixels) {
			t.Fatal("first oracle failed", v.name)
		}
		for i := range 6 {
			scene.change(i + 17)
			v.render()
		}
		times := make([]time.Duration, count)
		transform := make([]time.Duration, count)
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		for i := range times {
			start := time.Now()
			scene.change(i + 23)
			transform[i] = time.Since(start)
			v.render()
			times[i] = time.Since(start)
		}
		runtime.ReadMemStats(&after)
		renderDynamicDense(ref, scene.ops)
		if !slices.Equal(f.Pixels, ref.Pixels) {
			t.Fatal("last oracle failed", v.name)
		}
		// Restore first reference for the next variant (which also uses frame 5).
		scene.change(5)
		renderDynamicDense(ref, scene.ops)
		t.Logf("%s total p50/p95/p99=%s transform=%s allocated/frame=%.2f bytes %.3f allocs", v.name, vStats(times), vStats(transform), float64(after.TotalAlloc-before.TotalAlloc)/float64(count), float64(after.Mallocs-before.Mallocs)/float64(count))
	}
}

func TestDynamicOpaqueTileProof(t *testing.T) {
	const w, h = 133, 99
	bounds := image.Rect(0, 0, w, h)
	makeRect := func(x, y, ww, hh float64, opacity uint8, color uint32) GeometryDraw {
		p := roundedPath(x, y, ww, hh, 0)
		return GeometryDraw{p, bbox(p, w, h), NonZero, color, opacity}
	}
	ref, got := New(w, h), New(w, h)
	c, e := NewDynamicComposer(w, h, 32, 4, DynamicTiledCull, CoverageSIMDBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for i := range 10 {
		ops := []GeometryDraw{
			makeRect(0, 0, w, h, 255, 0x112233),
			makeRect(float64(i)*.13, 0, 97, 80, 254, 0x444455), // cannot occlude
			makeRect(0, 0, 64, 64, 255, 0xee7777),              // exactly fully covers four tiles
			makeRect(13.0625, 7.0625, 84, 70, 140, 0x44aa77),   // partial/translucent
			makeRect(0, 64, 64, 35, 255, 0x222244),
		}
		var ws CoverageWorkspace
		var m StripMask
		ws.CompileBuckets(&ops[2].Path, ops[2].Bounds, ops[2].Rule, &m)
		if !maskCoversTile(&m, image.Rect(0, 0, 32, 32)) || maskCoversTile(&m, bounds) {
			t.Fatal("invalid tile coverage proof")
		}
		renderDynamicDense(ref, ops)
		for _, mode := range AvailableSIMD() {
			if e := c.Render(got, ops, dynamicBg, mode); e != nil {
				t.Fatal(e)
			}
			if !slices.Equal(ref.Pixels, got.Pixels) {
				t.Fatal("opaque tile culling differs", i, mode)
			}
		}
	}
}
