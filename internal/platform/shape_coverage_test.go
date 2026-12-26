//go:build !android && (linux || (windows && amd64))

package platform

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
)

func openShapeFixture(t *testing.T, w, h int) (*Window, *AtlasRenderer) {
	t.Helper()
	switch os.Getenv("VOA_SHAPE_BACKEND") {
	case "", "own", "gpu":
		if os.Getenv("VOA_SHAPE_BACKEND") != "gpu" && os.Getenv("SDL_VIDEODRIVER") == "" {
			t.Setenv("SDL_VIDEODRIVER", "dummy")
		}
		policy := CPU
		if os.Getenv("VOA_SHAPE_BACKEND") == "gpu" {
			policy = GPU
		}
		window, a, e := openDefaultTestRenderer(t, "Native shape coverage", w, h, policy)
		if e != nil {
			t.Fatal(e)
		}
		t.Log(window.Backend())
		return window, a
	}
	accel := os.Getenv("VOA_SHAPE_BACKEND") == "gl"
	if os.Getenv("SDL_VIDEODRIVER") == "" && !accel {
		t.Setenv("SDL_VIDEODRIVER", "dummy")
	}
	window, e := OpenBackend("Native shape coverage", w, h, accel)
	if e != nil {
		t.Fatal(e)
	}
	a, e := NewAtlasRenderer(window)
	if e != nil {
		window.Close()
		t.Fatal(e)
	}
	if os.Getenv("VOA_SHAPE_BACKEND") == "blend2d" {
		if e = a.UseTiledBlend2D(1, true); e != nil {
			a.Close()
			window.Close()
			t.Fatal(e)
		}
	}
	t.Log(window.Backend())
	return window, a
}

func shapeFixture(b Rect, r, bw float64, fg, bg Color) *Node {
	n := scene.Box("")
	n.Absolute = &b
	n.Style.Radius = r
	n.Style.BG = fg
	if bw > 0 {
		n.Style.Border = true
		n.Style.BorderWidth = bw
		n.Style.Stroke = fg
		n.Style.BG = bg
	}
	return n
}

type coverageExpected struct {
	b       Rect
	r, bw   float64
	fg, bg  Color
	tr      ownraster.ShapeTransform
	opacity float64
}

func expectedShapePixels(w, h int, base uint32, shapes ...coverageExpected) []uint32 {
	data := make([]uint32, w*h)
	for i := range data {
		data[i] = base
	}
	var scratch ownraster.CoverageScratch
	var runs []ownraster.CoverageRect
	for _, shape := range shapes {
		runs = scratch.RoundedCoverage(runs, ownraster.Rect(shape.b), shape.r, shape.bw, shape.tr, image.Rect(0, 0, w, h))
		for _, s := range runs {
			// This is independent of the native mesh and its color mixing.
			o, i := float64(s.Outer)/255, float64(s.Inner)/255
			sc, ic := (o-i)*shape.opacity, i*shape.opacity
			if shape.bg == 0 {
				ic = 0
			}
			for y := s.Rect.Min.Y; y < s.Rect.Max.Y; y++ {
				for x := s.Rect.Min.X; x < s.Rect.Max.X; x++ {
					at := y*w + x
					prev := data[at]
					var color uint32
					for _, shift := range []uint{0, 8, 16} {
						channel := float64((prev>>shift)&255)*(1-sc-ic) + float64((uint32(shape.fg)>>shift)&255)*sc + float64((uint32(shape.bg)>>shift)&255)*ic
						color |= uint32(math.Round(channel)) << shift
					}
					data[at] = color
				}
			}
		}
	}
	return data
}

func shapeAbs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

func compareShapeCapture(t *testing.T, path string, w, h int, want []uint32) {
	t.Helper()
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(f)
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if im.Bounds().Dx() != w || im.Bounds().Dy() != h {
		t.Fatal("capture dimensions differ")
	}
	maxErr, bad := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, _ := im.At(x, y).RGBA()
			p := want[y*w+x]
			err := max(shapeAbs(int(r>>8)-int(p>>16&255)), shapeAbs(int(g>>8)-int(p>>8&255)), shapeAbs(int(b>>8)-int(p&255)))
			maxErr = max(maxErr, err)
			if err > 4 {
				bad++
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%s: %d pixels exceed 4-channel-level error, worst %d", filepath.Base(path), bad, maxErr)
	}
}

func TestNativeRoundedShapeMorph(t *testing.T) {
	const w, h = 224, 128
	window, a := openShapeFixture(t, w, h)
	defer window.Close()
	defer a.Close()
	dir := os.Getenv("VOA_SHAPE_CAPTURE_DIR")
	steps := 12
	if dir == "" {
		dir = t.TempDir()
	} else {
		steps = 180
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	identity := ownraster.ShapeTransform{Scale: 1}
	for frame := 0; frame <= steps; frame++ {
		root := scene.Box("bg-white")
		var expected []coverageExpected
		for col, scale := range []float64{1, 1.25, 1.5, 2} {
			d := 18 * scale
			r := d / 2 * (1 - float64(frame)/float64(steps))
			for row := 0; row < 2; row++ {
				b := Rect{X: 5.25 + float64(col)*54, Y: 6.75 + float64(row)*60, W: d, H: d}
				bw := 0.0
				bg := Color(0)
				if row == 1 {
					bw = scale
					if col%2 == 0 {
						bg = Color(0xe9edf5)
					}
				}
				n := shapeFixture(b, r, bw, Color(0x4f46e5), bg)
				root.Children = append(root.Children, n)
				expected = append(expected, coverageExpected{b: b, r: r, bw: bw, fg: 0x4f46e5, bg: bg, tr: identity, opacity: 1})
			}
		}
		path := filepath.Join(dir, fmt.Sprintf("morph-%03d.png", frame))
		if _, err := a.Frame(root, true, path); err != nil {
			t.Fatal(err)
		}
		compareShapeCapture(t, path, w, h, expectedShapePixels(w, h, 0xffffff, expected...))
	}
}

func TestNativeShapeMotionCoverage(t *testing.T) {
	const w, h = 100, 100
	window, a := openShapeFixture(t, w, h)
	defer window.Close()
	defer a.Close()
	dir := t.TempDir()
	b := Rect{X: -3.25, Y: 30.75, W: 32, H: 27}
	n := shapeFixture(b, 8.5, 1.25, Color(0x4f46e5), Color(0xe9edf5))
	root := scene.Box("bg-white", n)
	if _, err := a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	for i, p := range []LayerPose{
		{Node: n, X: 12, Y: 0, Scale: 1, Opacity: 1}, // clipped geometry moves into view
		{Node: n, X: 34.6, Y: 12.35, Scale: .84, Angle: .4, Opacity: .8},
		{Node: n, X: 50.5, Y: 5.5, Scale: 1.35, Angle: -.7, Opacity: 1},
		{Node: n, X: 12, Y: 0, Scale: 1, Opacity: 0},
	} {
		path := filepath.Join(dir, fmt.Sprintf("pose-%d.png", i))
		if _, err := a.MotionFrame([]LayerPose{p}, path); err != nil {
			t.Fatal(err)
		}
		tr := ownraster.ShapeTransform{Center: ownraster.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2}, X: p.X, Y: p.Y, Scale: p.Scale, Angle: p.Angle}
		compareShapeCapture(t, path, w, h, expectedShapePixels(w, h, 0xffffff, coverageExpected{b: b, r: 8.5, bw: 1.25, fg: 0x4f46e5, bg: 0xe9edf5, tr: tr, opacity: p.Opacity}))
	}
}

// BenchmarkNativeRoundedShapeScene compares the old vector mesh against the
// production coverage path using equal layouts, colors and native presentation.
// It includes full frame preparation, submit and presentation, not PNG capture.
func BenchmarkNativeRoundedShapeScene(b *testing.B) {
	if os.Getenv("VOA_SHAPE_BENCH") != "1" {
		b.Skip("set VOA_SHAPE_BENCH=1")
	}
	const w, h = 1280, 720
	for _, work := range []struct {
		name    string
		n       int
		dynamic bool
	}{{"static-180", 180, false}, {"morph-12", 12, true}} {
		for _, legacy := range []bool{true, false} {
			label := "coverage"
			if legacy {
				label = "previous-mesh"
			}
			b.Run(work.name+"/"+label, func(b *testing.B) {
				window, e := OpenBackend("Shape benchmark", w, h, false)
				if e != nil {
					b.Fatal(e)
				}
				defer window.Close()
				a, e := NewAtlasRenderer(window)
				if e != nil {
					b.Fatal(e)
				}
				defer a.Close()
				if os.Getenv("VOA_SHAPE_BACKEND") == "blend2d" {
					if e = a.UseTiledBlend2D(1, false); e != nil {
						b.Fatal(e)
					}
				}
				a.shapeCoverage.vectorReference = legacy
				root := scene.Box("bg-white")
				for i := 0; i < work.n; i++ {
					x, y := 6.25+float64(i%15)*84, 5.75+float64(i/15)*58
					r := Rect{X: x, Y: y, W: 76, H: 50}
					n := shapeFixture(r, 8, 1, 0x4f46e5, 0xffffff)
					root.Children = append(root.Children, n)
				}
				if _, e = a.Frame(root, true, ""); e != nil {
					b.Fatal(e)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if work.dynamic {
						for _, n := range root.Children {
							n.Style.Radius = float64(i%181) * 25 / 180
						}
					}
					if _, e = a.Frame(root, true, ""); e != nil {
						b.Fatal(e)
					}
				}
				b.StopTimer()
				b.ReportMetric(float64(len(a.solid)), "vertices")
			})
		}
	}
}
