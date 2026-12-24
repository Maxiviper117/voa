package gpuraster

import (
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
)

type organicShape struct {
	x, y, r float64
	color   uint32
	opacity uint8
	rule    ownraster.FillRule
}

func organicFixture(w, h, n int) []organicShape {
	rng := rand.New(rand.NewSource(927361))
	colors := []uint32{0x38bdf8, 0xa78bfa, 0x2dd4bf, 0xfb923c, 0xf472b6, 0x60a5fa, 0xe2e8f0, 0x818cf8}
	shapes := make([]organicShape, n)
	for i := range shapes {
		sh := organicShape{x: rng.Float64() * float64(w), y: rng.Float64() * float64(h), r: (22 + rng.Float64()*80) * float64(w) / 1920, color: colors[i%len(colors)], opacity: uint8(125 + rng.Intn(100)), rule: ownraster.NonZero}
		if i%4 == 0 {
			sh.opacity = 255
		}
		if i%7 == 0 {
			sh.rule = ownraster.EvenOdd
		}
		shapes[i] = sh
	}
	return shapes
}
func animate(shapes []organicShape, frame int) []ownraster.CurveDraw {
	out := make([]ownraster.CurveDraw, len(shapes))
	for i, s := range shapes {
		sn, cs := math.Sincos(float64(frame)*.065 + float64(i)*.31)
		x, y := s.x+sn*12, s.y+cs*9
		rx, ry := s.r*(1+sn*.25), s.r*(.8+cs*.25)
		p := path(s.rule, s.opacity, s.color, move(x+rx, y),
			cubic(x+rx*(1.15+cs*.18), y+ry*.8, x-rx*.4, y+ry*(1.25+sn*.25), x-rx*.85, y+ry*.2),
			cubic(x-rx*(1.3+sn*.25), y-ry*.95, x+rx*.45, y-ry*(1.3+cs*.23), x+rx, y), closePath())
		if s.rule == ownraster.EvenOdd {
			k := .5522847498307936
			ix, iy := rx*.34, ry*.34
			p.Commands = append(p.Commands, move(x+ix, y),
				cubic(x+ix, y+iy*k, x+ix*k, y+iy, x, y+iy),
				cubic(x-ix*k, y+iy, x-ix, y+iy*k, x-ix, y),
				cubic(x-ix, y-iy*k, x-ix*k, y-iy, x, y-iy),
				cubic(x+ix*k, y-iy, x+ix, y-iy*k, x+ix, y), closePath())
		}
		out[i] = p
	}
	return out
}
func setting(name string, defaultValue int) int {
	if n, e := strconv.Atoi(os.Getenv(name)); e == nil && n > 0 {
		return n
	}
	return defaultValue
}
func TestComputeFullHD(t *testing.T) {
	if os.Getenv("VOA_GPU_HEAVY") == "" {
		t.Skip("set VOA_GPU_HEAVY=1")
	}
	w := setting("VOA_GPU_WIDTH", 1920)
	h := w * 9 / 16
	n := setting("VOA_GPU_PATHS", 180)
	frames := setting("VOA_GPU_FRAMES", 6)
	g := newGPU(t, w, h, 2048)
	cpu, e := ownraster.NewDynamicComposer(w, h, 32, 2, ownraster.DynamicStaged, ownraster.CoverageBuckets)
	if e != nil {
		t.Fatal(e)
	}
	defer cpu.Close()
	a, b := ownraster.New(w, h), ownraster.New(w, h)
	shapes := organicFixture(w, h, n)
	var gpu, cp, readback []time.Duration
	var st Stats
	for i := 0; i < frames+2; i++ {
		ops := animate(shapes, i)
		now := time.Now()
		if i%2 == 0 {
			if e = cpu.RenderCurves(b, ops, bg, ownraster.Scalar); e != nil {
				t.Fatal(e)
			}
		}
		cpuBefore := time.Since(now)
		now = time.Now()
		st, e = g.Render(ops, bg)
		if e != nil {
			t.Fatal(e)
		}
		gt := time.Since(now)
		now = time.Now()
		if e = g.Readback(a.Pixels); e != nil {
			t.Fatal(e)
		}
		rt := time.Since(now)
		if i%2 != 0 {
			now = time.Now()
			if e = cpu.RenderCurves(b, ops, bg, ownraster.Scalar); e != nil {
				t.Fatal(e)
			}
			cpuBefore = time.Since(now)
		}
		if !slices.Equal(a.Pixels, b.Pixels) {
			for j, v := range a.Pixels {
				if v != b.Pixels[j] {
					t.Fatalf("frame %d mismatch at %d,%d: GL=%08x CPU=%08x", i, j%w, j/w, v, b.Pixels[j])
				}
			}
		}
		if i >= 2 {
			gpu = append(gpu, gt)
			cp = append(cp, cpuBefore)
			readback = append(readback, rt)
			t.Logf("frame %d: compute %s, CPU %s, diagnostic readback %s, upload %d B", i, gt, cpuBefore, rt, st.UploadBytes)
		}
	}
	if path := os.Getenv("VOA_GPU_OUTPUT"); path != "" {
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			t.Fatal(e)
		}
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, a.Image())
		closeErr := f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	t.Logf("%dx%d, %d changing organic curves; %d timed frames all pixel-identical. Compute median %s, max %s, CPU scalar 2-worker median %s; diagnostic readback median %s. Upload %d bytes vs framebuffer %d bytes.", w, h, n, frames, median(gpu), gpu[len(gpu)-1], median(cp), median(readback), st.UploadBytes, w*h*4)
}
