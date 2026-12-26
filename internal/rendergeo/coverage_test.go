package rendergeo

import (
	"image"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

func pixels(batch CoverageBatch, clip image.Rectangle) []uint16 {
	data := make([]uint16, clip.Dx()*clip.Dy())
	for _, r := range batch.Runs {
		b := r.Rect.Add(batch.Offset).Intersect(clip)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				data[(y-clip.Min.Y)*clip.Dx()+x-clip.Min.X] = uint16(r.Outer)<<8 | uint16(r.Inner)
			}
		}
	}
	return data
}
func TestSharedCoverageExact(t *testing.T) {
	var cache CoverageCache
	var ref ownraster.CoverageScratch
	rng := rand.New(rand.NewPCG(9, 17))
	clip := image.Rect(0, 0, 100, 80)
	for i := 0; i < 600; i++ {
		b := ownraster.Rect{X: float64(rng.IntN(300)-70) / 4, Y: float64(rng.IntN(200)-45) / 4, W: float64(rng.IntN(180)+8) / 4, H: float64(rng.IntN(100)+8) / 4}
		radius, border := float64(rng.IntN(40))/4, float64(rng.IntN(12))/4
		if i%4 == 0 {
			radius = 0
			border = 0
			b.X = float64(int(b.X))
			b.Y = float64(int(b.Y))
			b.W = float64(int(b.W))
			b.H = float64(int(b.H))
		}
		want := pixels(CoverageBatch{Runs: ref.RoundedCoverage(nil, b, radius, border, ownraster.ShapeTransform{Scale: 1}, clip)}, clip)
		got := pixels(cache.Static(b, radius, border, clip), clip)
		if !slices.Equal(got, want) {
			t.Fatalf("static coverage sample %d", i)
		}
		if !slices.Equal(pixels(cache.Static(b, radius, border, clip), clip), want) {
			t.Fatal("warm cache changed pixels")
		}
		tr := ownraster.ShapeTransform{Center: ownraster.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, X: .25, Y: -.75, Scale: .85, Angle: .13}
		want = pixels(CoverageBatch{Runs: ref.RoundedCoverage(nil, b, radius, border, tr, clip)}, clip)
		if !slices.Equal(pixels(cache.Transformed(b, radius, border, tr, clip), clip), want) {
			t.Fatalf("motion coverage sample %d", i)
		}
	}
	if len(cache.cache) > maxCoverageEntries || cache.cachedRects > maxCoverageRects {
		t.Fatal("unbounded coverage cache")
	}
}
func TestSharedShapePaint(t *testing.T) {
	s := style.Style{BG: 0xffffee, Border: true, BorderWidth: 1.5, Stroke: 0x111111, Radius: 8, RingWidth: 2, RingColor: 0x123456, PX: 6}
	n := &scene.Node{Kind: "input", Label: "ABC", Caret: 2, SelectionStart: 1, SelectionEnd: 2, Bounds: scene.Rect{X: 10, Y: 20, W: 100, H: 40}, IMEGeneration: 1, IMEPreedit: &scene.IMEPreedit{MarkOnly: true, AnchorStart: 0, AnchorEnd: 1, Anchored: true}}
	var scratch [5]Shape
	shapes := BaseShapes(scratch[:0], n.Bounds, s)
	shapes = EditorShapes(shapes, n.Bounds, s, n.TextPresentation(), 1, func(i int) float64 { return float64(i) * 10 })
	if len(shapes) != 5 {
		t.Fatal(shapes)
	}
	if shapes[0].Bounds != (scene.Rect{X: 8, Y: 18, W: 104, H: 44}) || shapes[0].Stroke != s.RingColor || shapes[1].Bounds != n.Bounds || shapes[1].Background != s.BG || shapes[2].Bounds != (scene.Rect{X: 26, Y: 25, W: 10, H: 30}) || shapes[3].Bounds != (scene.Rect{X: 16, Y: 55, W: 10, H: 1}) || shapes[4].Bounds != (scene.Rect{X: 37, Y: 29, W: 1.5, H: 22}) {
		t.Fatal(shapes)
	}
	if n.Label != "ABC" || n.SelectionStart != 1 || n.SelectionEnd != 2 {
		t.Fatal("paint changed semantic model")
	}
	if c, a := CoveredColor(200, 100, 0xff0000, 0x0000ff); c != 0x800080 || a != 200 {
		t.Fatal(c, a)
	}
	if c, a := CoveredColor(200, 100, 0xff0000, 0); c != 0xff0000 || a != 100 {
		t.Fatal(c, a)
	}
}
func BenchmarkWarmCoverage(b *testing.B) {
	var c CoverageCache
	bounds := ownraster.Rect{X: 10.25, Y: 20.5, W: 140, H: 38}
	clip := image.Rect(0, 0, 400, 300)
	_ = c.Static(bounds, 8, 1, clip)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = c.Static(bounds, 8, 1, clip)
	}
}
