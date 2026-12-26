package ownraster

import (
	"image"
	"slices"
	"testing"
)

func TestColorGlyphComposition(t *testing.T) {
	pixels := []uint32{0xffff0000, 0x80004080, 0, 0xff00ff00}
	m, err := NewColorGlyph(2, 2, pixels)
	if err != nil {
		t.Fatal(err)
	}
	pixels[0] = 0
	c, err := NewRetainedCanvas(144, 80)
	if err != nil {
		t.Fatal(err)
	}
	p := MaskPaint{Mask: m, Src: Rect{W: 2, H: 2}, P0: Point{X: 3, Y: 3}, P1: Point{X: 5, Y: 3}, P3: Point{X: 3, Y: 5}, Color: 0x123456, Opacity: 255, Glyph: true}
	draw := func(bg uint32, p MaskPaint) CanvasStats {
		c.Begin()
		c.AddSpans([]PixelSpan{{Rect: image.Rect(0, 0, 144, 80), Color: bg, Alpha: 255}})
		if e := c.AddMask(p); e != nil {
			t.Fatal(e)
		}
		return c.Render()
	}
	at := func(x, y int) uint32 { return c.Surface.Pixels[y*c.Surface.W+x] }
	draw(0xffffff, p)
	if at(3, 3) != 0xffff0000 || at(4, 3) != 0xff7fbfff || at(3, 4) != 0xffffffff || at(4, 4) != 0xff00ff00 {
		t.Fatal("white composition", at(3, 3), at(4, 3), at(3, 4), at(4, 4))
	}
	draw(0, p)
	if at(4, 3) != 0xff004080 {
		t.Fatal("dark composition")
	}
	p.Opacity = 128
	draw(0, p)
	if at(3, 3) != 0xff800000 || at(4, 3) != 0xff002040 {
		t.Fatal("opacity")
	}
	p.Opacity = 255
	p.Src = Rect{X: 1, W: 1, H: 2}
	p.P1.X = 4
	draw(0, p)
	if at(3, 3) != 0xff004080 || at(4, 3) != 0xff000000 {
		t.Fatal("crop")
	}
	p.Src = Rect{W: 2, H: 2}
	p.P0.X = 3.5
	p.P1.X = 5.5
	p.P3.X = 3.5
	draw(0, p)
	if at(3, 3) != 0xff800000 || at(4, 3) != 0xff802040 || at(5, 3) != 0xff002040 {
		t.Fatalf("fractional: %x %x %x", at(3, 3), at(4, 3), at(5, 3))
	}
	p.P0 = Point{X: 10, Y: 10}
	p.P1 = Point{X: 10, Y: 12}
	p.P3 = Point{X: 8, Y: 10}
	draw(0, p)
	if at(9, 10)&0xff0000 == 0 || at(8, 11)&0xff00 == 0 {
		t.Fatal("rotated color")
	}
	before := slices.Clone(c.Surface.Pixels)
	if st := draw(0, p); st.Pixels != 0 || !slices.Equal(before, c.Surface.Pixels) {
		t.Fatal("idle")
	}
	c.Begin()
	if e := c.AddMask(p); e != nil {
		t.Fatal(e)
	}
	frozen := c.Freeze()
	c.Begin()
	c.AppendFrozen(frozen)
	c.Render()
	if at(9, 10)&0xff0000 == 0 {
		t.Fatal("frozen color")
	}
	if _, e := NewColorGlyph(1, 1, []uint32{0x80000081}); e == nil {
		t.Fatal("nonpremul accepted")
	}
}
