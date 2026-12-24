package ownraster

import (
	"image"
	"math/rand"
	"slices"
	"testing"
)

func slowBlend(dst, src uint32, a uint8) uint32 {
	v := uint32(a)
	u := 255 - v
	return 0xff000000 | ((v*((src>>16)&255)+u*((dst>>16)&255)+127)/255)<<16 | ((v*((src>>8)&255)+u*((dst>>8)&255)+127)/255)<<8 | ((v*(src&255) + u*(dst&255) + 127) / 255)
}
func TestPackedBlendExact(t *testing.T) {
	for a := 0; a < 256; a++ {
		for s := 0; s < 256; s++ {
			for d := 0; d < 256; d++ {
				src := uint32(s<<16 | d<<8 | s)
				dst := uint32(0xff000000 | d<<16 | s<<8 | d)
				if got, want := blend(dst, src, uint8(a)), slowBlend(dst, src, uint8(a)); got != want {
					t.Fatalf("%x != %x for %x %x %d", got, want, dst, src, a)
				}
			}
		}
	}
}
func TestSparseMaskAgainstDense(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	for range 1000 {
		w, h := 1+rng.Intn(25), 1+rng.Intn(25)
		a := make([]uint8, w*h)
		for i := range a {
			if rng.Intn(3) == 0 {
				a[i] = uint8(rng.Intn(256))
			}
		}
		x, y := rng.Intn(40)-15, rng.Intn(40)-15
		c := rng.Uint32() & 0xffffff
		clip := image.Rect(3, 4, 28, 26)
		p, q := New(30, 30), New(30, 30)
		p.Clear(0x123456)
		q.Clear(0x123456)
		p.PaintMask(x, y, NewMask(w, h, a), c, clip)
		for iy := 0; iy < h; iy++ {
			for ix := 0; ix < w; ix++ {
				xx, yy := ix+x, iy+y
				if image.Pt(xx, yy).In(clip) {
					i := yy*q.W + xx
					q.Pixels[i] = slowBlend(q.Pixels[i], c, a[iy*w+ix])
				}
			}
		}
		if !slices.Equal(p.Pixels, q.Pixels) {
			t.Fatal("sparse mask mismatch")
		}
	}
}
func TestRectCornerAndClipping(t *testing.T) {
	p := New(20, 20)
	p.Clear(0x000000)
	cache := &CornerCache{}
	p.Round(Rect{2, 2, 16, 16}, 5, 0xffffff, cache)
	if p.Pixels[2*20+2] != 0xff000000 || p.Pixels[10*20+10] != 0xffffffff || p.Pixels[1*20+1] != 0xff000000 {
		t.Fatal("invalid corner coverage")
	}
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if p.Pixels[y*20+x] != p.Pixels[y*20+19-x] || p.Pixels[y*20+x] != p.Pixels[(19-y)*20+x] {
				t.Fatal("asymmetric corner")
			}
		}
	}
	p.Clear(0)
	p.Fill(Rect{-.5, 1, 1, 1}, 0xffffff)
	if p.Pixels[20] != 0xff808080 {
		t.Fatalf("fractional clip %x", p.Pixels[20])
	}
}
