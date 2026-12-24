package gpuraster

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"slices"
	"sort"
	"testing"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

const bg = uint32(0xff10233a)

func pt(x, y float64) ownraster.Point { return ownraster.Point{X: x, Y: y} }
func move(x, y float64) ownraster.CurveCommand {
	return ownraster.CurveCommand{Verb: ownraster.CurveMove, A: pt(x, y)}
}
func line(x, y float64) ownraster.CurveCommand {
	return ownraster.CurveCommand{Verb: ownraster.CurveLine, A: pt(x, y)}
}
func quad(a, b, c, d float64) ownraster.CurveCommand {
	return ownraster.CurveCommand{Verb: ownraster.CurveQuad, A: pt(a, b), B: pt(c, d)}
}
func cubic(a, b, c, d, e, f float64) ownraster.CurveCommand {
	return ownraster.CurveCommand{Verb: ownraster.CurveCubic, A: pt(a, b), B: pt(c, d), C: pt(e, f)}
}
func closePath() ownraster.CurveCommand { return ownraster.CurveCommand{Verb: ownraster.CurveClose} }
func path(rule ownraster.FillRule, opacity uint8, color uint32, cmds ...ownraster.CurveCommand) ownraster.CurveDraw {
	return ownraster.CurveDraw{Commands: cmds, Rule: rule, Opacity: opacity, Color: color}
}
func newGPU(t *testing.T, w, h, max int) *GPU {
	t.Helper()
	g, err := Open(w, h, max)
	if err != nil {
		if errors.Is(err, ErrUnavailable) && os.Getenv("VOA_GPU_REQUIRED") == "" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	t.Logf("GL renderer: %s, %s", g.Renderer, g.Version)
	t.Cleanup(func() {
		if e := g.Close(); e != nil {
			t.Error(e)
		}
	})
	return g
}
func compare(t *testing.T, g *GPU, c *ownraster.DynamicComposer, a, b *ownraster.Surface, ops []ownraster.CurveDraw) Stats {
	t.Helper()
	st, e := g.Render(ops, bg)
	if e != nil {
		t.Fatal(e)
	}
	if g.Texture() == 0 {
		t.Fatal("no device texture")
	}
	if e = g.Readback(a.Pixels); e != nil {
		t.Fatal(e)
	}
	if e = c.RenderCurves(b, ops, bg, ownraster.Scalar); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(a.Pixels, b.Pixels) {
		n := 0
		var first string
		for i, p := range a.Pixels {
			if q := b.Pixels[i]; p != q {
				n++
				if n == 1 {
					first = fmt.Sprintf("first at %d,%d GPU=%08x CPU=%08x", i%a.W, i/a.W, p, q)
				}
			}
		}
		t.Fatalf("%d differing pixels: %s", n, first)
	}
	return st
}
func TestPack(t *testing.T) {
	if unsafe.Sizeof(command{}) != 64 || unsafe.Sizeof(packedDraw{}) != 48 || unsafe.Sizeof(tile{}) != 8 {
		t.Fatal("incorrect std430 layout")
	}
	var s scene
	ops := []ownraster.CurveDraw{
		path(ownraster.NonZero, 255, 1, move(-5, -6), line(12, 2), line(2, 12), closePath()),
		path(ownraster.NonZero, 30, 2, move(4, 4), line(14, 4), line(14, 14), line(4, 14), closePath()),
		path(ownraster.NonZero, 255, 3, move(-15, -15), line(-1, -1), closePath()),
		path(ownraster.NonZero, 0, 4, move(1, 1), line(2, 2), closePath()),
	}
	st, e := pack(&s, 17, 17, ops)
	if e != nil {
		t.Fatal(e)
	}
	if st.Shapes != 2 || st.TileReferences != 8 || st.Commands != 9 {
		t.Fatalf("unexpected stats %+v", st)
	}
	for _, i := range []int{0, 1, 3, 4} {
		a := s.tiles[i]
		if a.Count != 2 || !slices.Equal(s.indices[a.Offset:a.Offset+a.Count], []uint32{0, 1}) {
			t.Fatal("wrong painter-order tile plan", i)
		}
	}
	if _, e = pack(&s, 17, 17, nil); e != nil || len(s.indices) != 0 || len(s.draws) != 0 {
		t.Fatal("stale frame")
	}
}
func TestComputeExact(t *testing.T) {
	const w, h = 109, 73
	g := newGPU(t, w, h, 2048)
	cpu, e := ownraster.NewDynamicComposer(w, h, 16, 1, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer cpu.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	// Fractional edges, clipped contours, holes, self-intersections, both
	// winding rules, opacity, degenerate/implicit contour closure.
	ops := []ownraster.CurveDraw{
		path(ownraster.NonZero, 255, 0xffdd7147, move(-2.3125, 3.0625), cubic(34.41, -2.3, 87.2, 11.52, 81.0625, 27.0625), quad(45.125, 71.9, 4.0625, 60.0625), closePath()),
		path(ownraster.EvenOdd, 143, 0xff50d1b4, move(3.0625, 10.0625), line(65.0625, 10.0625), line(65.0625, 53.0625), line(3.0625, 53.0625), closePath(), move(11.0625, 15.0625), line(56.0625, 15.0625), line(56.0625, 48.0625), line(11.0625, 48.0625), closePath()),
		path(ownraster.NonZero, 195, 0xff5775e9, move(32.25, 2.125), line(95.5, 62.125), line(35.5, 62.125), line(94.5, 2.125)),
		path(ownraster.EvenOdd, 220, 0xffca399d, move(63.5, 8.125), line(102.5, 65.125), line(63.5, 65.125), line(102.5, 8.125)),
		path(ownraster.NonZero, 255, 0xffe4e1c8, move(95.0625, 15.0625), quad(120.01, 15.02, 95.0625, 15.0625), quad(93.5, 62.2, 90.0625, 64.0625), line(90.0625, 1.0625)),
	}
	st := compare(t, g, cpu, a, b, ops)
	t.Logf("exact fixed scene, geometry transfer %+v; texture bytes=%d", st, w*h*4)
	rng := rand.New(rand.NewSource(171))
	for frame := 0; frame < 12; frame++ {
		ops = fixture(rng, w, h, 8)
		compare(t, g, cpu, a, b, ops)
	}
	// Vertices close to a sample-center boundary, negative clip origin.
	near := math.Nextafter(12.0625, math.Inf(1))
	compare(t, g, cpu, a, b, []ownraster.CurveDraw{
		path(ownraster.NonZero, 255, 0xffbde26f, move(-15, near), line(45, near), line(45, 55.0625), line(-15, 55.0625), closePath()),
	})
	compare(t, g, cpu, a, b, nil)
	invalid := []ownraster.CurveDraw{path(ownraster.NonZero, 255, 0, move(math.NaN(), 1), line(2, 3))}
	if _, e = g.Render(invalid, bg); e == nil || g.Texture() != 0 {
		t.Fatal("invalid frame published")
	}
	if e = g.Readback(a.Pixels); e == nil {
		t.Fatal("invalid frame readback")
	}
	compare(t, g, cpu, a, b, ops[:1])
}
func TestComputeOverflow(t *testing.T) {
	g := newGPU(t, 41, 29, 2)
	if _, e := g.Render([]ownraster.CurveDraw{path(ownraster.NonZero, 255, 1, move(1, 1), line(21, 1), line(21, 21), line(1, 21), closePath())}, bg); e == nil || g.Texture() != 0 {
		t.Fatal("partial overflow frame published")
	}
	if _, e := g.Render(nil, bg); e != nil || g.Texture() == 0 {
		t.Fatal("empty recovery", e)
	}
}

func TestComputeCrossingOverflow(t *testing.T) {
	g := newGPU(t, 40, 30, 2048)
	commands := make([]ownraster.CurveCommand, 0, 40*5)
	// Forty overlapping closed contours allocate eighty crossings per row,
	// deliberately above the average compact crossing pool capacity.
	for i := 0; i < 40; i++ {
		x := 1 + float64(i%4)*.125
		commands = append(commands, move(x, 2.0625), line(x+30, 2.0625), line(x+30, 26.0625), line(x, 26.0625), closePath())
	}
	ops := []ownraster.CurveDraw{path(ownraster.NonZero, 191, 0xffca90ff, commands...)}
	if _, e := g.Render(ops, bg); e == nil || g.Texture() != 0 {
		t.Fatal("crossing overflow frame published")
	}
	c := newCanvas(40, 30, 1, g, "")
	defer c.Close()
	frame, e := c.Render(ops, bg)
	if e != nil || frame.CPU == nil || frame.Texture != 0 {
		t.Fatal("crossing overflow failed CPU fallback", e)
	}
	if frame.CPU.Pixels[10*40+10] == bg {
		t.Fatal("fallback lost interior")
	}
	frame, e = c.Render(nil, bg)
	if e != nil || frame.Texture == 0 {
		t.Fatal("crossing overflow could not recover", e)
	}
}

func fixture(r *rand.Rand, w, h, n int) []ownraster.CurveDraw {
	ops := make([]ownraster.CurveDraw, n)
	for i := range ops {
		x := r.Float64()*float64(w) - 7
		y := r.Float64()*float64(h) - 7
		dx, dy := 5+r.Float64()*18, 5+r.Float64()*18
		ops[i] = path(ownraster.FillRule(i%2), uint8(90+r.Intn(166)), r.Uint32(),
			move(x, y), cubic(x+dx*.2, y-dy*.4, x+dx*1.3, y+dy*.1, x+dx, y+dy),
			quad(x-dx*.4, y+dy*1.3, x, y), closePath())
	}
	return ops
}
func median(v []time.Duration) time.Duration {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[len(v)/2]
}
func TestComputeTimings(t *testing.T) {
	if os.Getenv("VOA_GPU_BENCH") == "" {
		t.Skip("set VOA_GPU_BENCH=1")
	}
	const w, h = 320, 180
	const n = 36
	g := newGPU(t, w, h, 1024)
	cpu, e := ownraster.NewDynamicComposer(w, h, 16, 2, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer cpu.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	rng := rand.New(rand.NewSource(20261224))
	var gpu, cp, read []time.Duration
	var st Stats
	for i := 0; i < 15; i++ {
		ops := fixture(rng, w, h, n)
		start := time.Now()
		st, e = g.Render(ops, bg)
		if e != nil {
			t.Fatal(e)
		}
		elapsed := time.Since(start)
		start = time.Now()
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		reread := time.Since(start)
		start = time.Now()
		if e = cpu.RenderCurves(b, ops, bg, ownraster.Scalar); e != nil {
			t.Fatal(e)
		}
		celapsed := time.Since(start)
		if !slices.Equal(a.Pixels, b.Pixels) {
			t.Fatal("changing geometry mismatch", i)
		}
		if i >= 3 {
			gpu = append(gpu, elapsed)
			cp = append(cp, celapsed)
			read = append(read, reread)
		}
	}
	t.Logf("%dx%d, %d freshly generated curves, 12 timed frames exact: GL compute (including upload+finish+8-byte status) median %s p95 %s; pixel readback median %s; CPU ownraster (2 workers scalar) median %s; last upload %d bytes vs CPU pixel transfer %d bytes", w, h, n, median(gpu), gpu[len(gpu)-1], median(read), median(cp), st.UploadBytes, w*h*4)
}
