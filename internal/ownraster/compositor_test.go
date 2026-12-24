package ownraster

import (
	"image"
	"math/rand"
	"slices"
	"testing"
)

func TestComposerOcclusionExact(t *testing.T) {
	rng := rand.New(rand.NewSource(1423))
	for iteration := range 25 {
		const w, h = 139, 85
		var ws CoverageWorkspace
		ops := make([]DrawOp, 0, 80)
		for j := range 80 {
			x, y := rng.Intn(w+20)-10, rng.Intn(h+20)-10
			rad := float64(8 + rng.Intn(35))
			p := circlePath(rad, rad, rad)
			b := image.Rect(0, 0, int(rad*2)+1, int(rad*2)+1)
			m := &StripMask{}
			ws.Compile(&p, b, NonZero, m)
			op := uint8(255)
			if j%3 == 0 {
				op = uint8(rng.Intn(256))
			}
			ops = append(ops, DrawOp{m, x, y, rng.Uint32() & 0xffffff, op})
		}
		reference := New(w, h)
		reference.Clear(0x101827)
		for _, o := range ops {
			reference.PaintStrips(o.X, o.Y, o.Mask, o.Color, o.Opacity, image.Rect(0, 0, w, h), Scalar)
		}
		for _, mode := range AvailableSIMD() {
			for _, workers := range []int{1, 2, 4} {
				r, e := NewComposer(w, h, workers, ops, true)
				if e != nil {
					t.Fatal(e)
				}
				f := New(w, h)
				if e = r.Render(f, 0x101827, mode); e != nil {
					t.Fatal(e)
				}
				if !slices.Equal(f.Pixels, reference.Pixels) {
					t.Fatal(iteration, mode, workers, "composition mismatch")
				}
				survived, original := r.CoverageWork()
				if survived > original {
					t.Fatal("occlusion increased pixel work")
				}
				r.Close()
			}
		}
	}
}
