package ownraster

import (
	"image"
	"math/rand"
	"testing"
)

func bruteMask(edges []Edge, b image.Rectangle, rule FillRule) []uint8 {
	a := make([]uint8, b.Dx()*b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			n := 0
			for sy := 0; sy < 8; sy++ {
				for sx := 0; sx < 8; sx++ {
					yy := float64(y+b.Min.Y) + (float64(sy)+.5)/8
					xx := float64(x+b.Min.X) + (float64(sx)+.5)/8
					winding := 0
					for _, e := range edges {
						if e.A.Y == e.B.Y || yy < min(e.A.Y, e.B.Y) || yy >= max(e.A.Y, e.B.Y) {
							continue
						}
						cross := e.A.X + (yy-e.A.Y)/(e.B.Y-e.A.Y)*(e.B.X-e.A.X)
						if cross <= xx {
							if e.B.Y > e.A.Y {
								winding++
							} else {
								winding--
							}
						}
					}
					if (rule == NonZero && winding != 0) || (rule == EvenOdd && winding%2 != 0) {
						n++
					}
				}
			}
			a[y*b.Dx()+x] = uint8((n*255 + 32) / 64)
		}
	}
	return a
}
func TestSparsePathOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	b := image.Rect(-2, -3, 19, 19)
	for i := range 100 {
		var p Path
		p.MoveTo(rng.Float64()*20-4, rng.Float64()*20-4)
		for range 6 {
			p.LineTo(rng.Float64()*24-5, rng.Float64()*24-5)
		}
		if i%2 == 0 {
			p.MoveTo(1, 2)
			p.CubicTo(16, 0, 0, 16, 15, 15)
			p.QuadTo(14, 7, 1, 2)
		}
		p.Close()
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			got, want := p.PathMask(b, rule).Alpha, bruteMask(p.edges, b, rule)
			for k := range got {
				if got[k] != want[k] {
					t.Fatalf("path %d rule %d pixel %d: %d != %d", i, rule, k, got[k], want[k])
				}
			}
		}
	}
}
