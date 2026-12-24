package ownraster

import (
	"image"
	"math"
	"slices"
	"testing"
)

func TestRetainedCanvasDamageAndOrder(t *testing.T) {
	c, e := NewRetainedCanvas(256, 192)
	if e != nil {
		t.Fatal(e)
	}
	mask := NewMask(3, 3, []uint8{0, 128, 0, 128, 255, 128, 0, 128, 0})
	draw := func(canvas *RetainedCanvas, x int, opacity uint8, glyph bool) {
		canvas.Begin()
		canvas.AddSpans([]PixelSpan{{Rect: image.Rect(0, 0, 256, 192), Color: 0xffffff, Alpha: 255}})
		canvas.AddSpans([]PixelSpan{{Rect: image.Rect(8, 8, 130, 110), Color: 0x336699, Alpha: 120}})
		canvas.AddSpans([]PixelSpan{{Rect: image.Rect(x, 24, x+20, 48), Color: 0x332211, Alpha: 190}})
		if e := canvas.AddMask(MaskPaint{Mask: mask, Src: Rect{W: 3, H: 3}, P0: Point{float64(x) + 2, 28}, P1: Point{float64(x) + 5, 28}, P3: Point{float64(x) + 2, 31}, Color: 0x22ccaa, Opacity: opacity, Glyph: glyph, PPEM: 13}); e != nil {
			t.Fatal(e)
		}
	}
	for i, phase := range []struct {
		x       int
		opacity uint8
		glyph   bool
	}{{12, 255, false}, {12, 255, false}, {97, 155, true}, {97, 155, true}, {-4, 0, false}} {
		draw(c, phase.x, phase.opacity, phase.glyph)
		stats := c.Render()
		fresh, _ := NewRetainedCanvas(256, 192)
		draw(fresh, phase.x, phase.opacity, phase.glyph)
		fresh.Render()
		if !slices.Equal(c.Surface.Pixels, fresh.Surface.Pixels) {
			t.Fatalf("phase %d retained differs from full replay", i)
		}
		if i == 0 && !stats.Full {
			t.Fatal("first frame must be fully populated")
		}
		if (i == 1 || i == 3) && (stats.Pixels != 0 || stats.Draws != 0) {
			t.Fatalf("identical frame repainted: %+v", stats)
		}
		if i == 2 && (stats.Full || stats.Tiles == 0 || stats.Pixels >= 256*192) {
			t.Fatalf("small motion not localized: %+v", stats)
		}
	}
}

func TestRetainedCanvasOwnMaskClipAndAffine(t *testing.T) {
	c, _ := NewRetainedCanvas(64, 64)
	mask := NewMask(3, 3, []uint8{255, 255, 255, 255, 255, 255, 255, 255, 255})
	c.Begin()
	c.AddSpans([]PixelSpan{{Rect: image.Rect(0, 0, 64, 64), Color: 0xffffff, Alpha: 255}})
	if err := c.AddMask(MaskPaint{Mask: mask, Src: Rect{X: 1, Y: 1, W: 1, H: 1}, P0: Point{10, 10}, P1: Point{11, 10}, P3: Point{10, 11}, Color: 0, Opacity: 128}); err != nil {
		t.Fatal(err)
	}
	a := .4
	sn, cs := math.Sincos(a)
	if err := c.AddMask(MaskPaint{Mask: mask, Src: Rect{W: 3, H: 3}, P0: Point{30.3, 20.6}, P1: Point{30.3 + 10*cs, 20.6 + 10*sn}, P3: Point{30.3 - 10*sn, 20.6 + 10*cs}, Color: 0x111111, Opacity: 255}); err != nil {
		t.Fatal(err)
	}
	c.Render()
	if c.Surface.Pixels[10*64+10]&255 != 127 || c.Surface.Pixels[9*64+10]&255 != 255 || c.Surface.Pixels[10*64+11]&255 != 255 {
		t.Fatal("cropped mask leaked or incorrect alpha")
	}
	n := 0
	for y := 15; y < 40; y++ {
		for x := 20; x < 48; x++ {
			if c.Surface.Pixels[y*64+x] != 0xffffffff {
				n++
			}
		}
	}
	if n < 60 || n > 150 {
		t.Fatalf("unexpected transformed mask coverage: %d", n)
	}
}

func TestRetainedCanvasFractionalMaskAndMergedDirtyRects(t *testing.T) {
	c, _ := NewRetainedCanvas(256, 256)
	mask := NewMask(3, 3, []uint8{255, 255, 255, 255, 255, 255, 255, 255, 255})
	draw := func(c *RetainedCanvas, x, y float64) {
		c.Begin()
		c.AddSpans([]PixelSpan{{Rect: image.Rect(0, 0, 256, 256), Color: 0xffffff, Alpha: 255}})
		if err := c.AddMask(MaskPaint{Mask: mask, Src: Rect{X: 1, Y: 1, W: 1, H: 1}, P0: Point{x, y}, P1: Point{x + 1, y}, P3: Point{x, y + 1}, Opacity: 255}); err != nil {
			t.Fatal(err)
		}
	}
	draw(c, 63.5, 63.5)
	c.Render()
	for y := 63; y <= 64; y++ {
		for x := 63; x <= 64; x++ {
			if got := c.Surface.Pixels[y*256+x] & 255; got != 191 {
				t.Fatalf("phase coverage at %d,%d: %d", x, y, got)
			}
		}
	}
	draw(c, 127.5, 127.5)
	st := c.Render()
	fresh, _ := NewRetainedCanvas(256, 256)
	draw(fresh, 127.5, 127.5)
	fresh.Render()
	if !slices.Equal(c.Surface.Pixels, fresh.Surface.Pixels) {
		t.Fatal("coalesced dirty regions differ from full raster")
	}
	pixels := 0
	for i, r := range st.Dirty {
		pixels += r.Dx() * r.Dy()
		for _, other := range st.Dirty[:i] {
			if r.Overlaps(other) {
				t.Fatal("dirty uploads overlap")
			}
		}
	}
	if pixels != st.Pixels || st.Full || st.Tiles != 7 {
		t.Fatalf("bad dirty area: %+v, pixels=%d", st, pixels)
	}
}
