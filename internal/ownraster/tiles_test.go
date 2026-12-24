package ownraster

import (
	"image"
	"math/rand"
	"slices"
	"testing"
)

func TestTileComposerExact(t *testing.T) {
	rng := rand.New(rand.NewSource(2336))
	const w, h = 139, 85
	for iteration := range 30 {
		var ws CoverageWorkspace
		ops := []DrawOp{}
		for i := range 80 {
			x, y := rng.Intn(w+20)-10, rng.Intn(h+20)-10
			rad := float64(8 + rng.Intn(40))
			p := circlePath(rad, rad, rad)
			m := &StripMask{}
			ws.Compile(&p, image.Rect(0, 0, int(rad*2)+1, int(rad*2)+1), NonZero, m)
			opacity := uint8(255)
			if i%3 == 0 {
				opacity = uint8(rng.Intn(256))
			}
			ops = append(ops, DrawOp{m, x, y, rng.Uint32() & 0xffffff, opacity})
		}
		ref := New(w, h)
		ref.Clear(0x123456)
		for _, op := range ops {
			ref.PaintStrips(op.X, op.Y, op.Mask, op.Color, op.Opacity, image.Rect(0, 0, w, h), Scalar)
		}
		for _, size := range []int{32, 64, 128} {
			for _, cull := range []bool{false, true} {
				r, e := NewTileComposer(w, h, size, 4, ops, cull)
				if e != nil {
					t.Fatal(e)
				}
				f := New(w, h)
				for _, m := range AvailableSIMD() {
					if e = r.Render(f, 0x123456, m); e != nil {
						t.Fatal(e)
					}
					if !slices.Equal(f.Pixels, ref.Pixels) {
						t.Fatal(iteration, size, cull, m, "tile pixels differ")
					}
				}
				a, b, _ := r.Work()
				if a > b {
					t.Fatal("invalid cull work")
				}
				r.Close()
			}
		}
	}
}
