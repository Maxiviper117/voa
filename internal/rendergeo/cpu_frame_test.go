package rendergeo

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"image"
	"math"
	"slices"
	"testing"
)

func TestCPUFrameBorrowedMaskAndRange(t *testing.T) {
	f, e := NewCPUFrame(32, 24)
	if e != nil {
		t.Fatal(e)
	}
	mask := ownraster.NewMask(2, 2, []byte{255, 64, 128, 255})
	entry := &MaskEntry{Mask: mask, Glyph: true, PPEM: 14}
	if !f.Register(0, entry, ownraster.Rect{W: 2, H: 2}) || f.Register(1, entry, ownraster.Rect{W: 2, H: 2}) || f.Register(-4, entry, ownraster.Rect{W: 2, H: 2}) {
		t.Fatal("mask index admission")
	}
	solid, si := AppendQuad(nil, nil, 0, 0, 32, 24, 0, 1, 0, 1, 0xffffff, 255)
	tex, ti := AppendQuad(nil, nil, 4, 4, 6, 6, 0, 0, 1, 1, 0x123456, 255)
	n := &scene.Node{Bounds: scene.Rect{X: 4, Y: 4, W: 2, H: 2}}
	p := []LayerPose{{Node: n, Scale: 1, Opacity: 1}}
	solids := []Span{{Start: 4, End: 4, IndexStart: 6, IndexEnd: 6}}
	text := []Span{{0, 4, 0, 6}}
	if _, e = f.DrawMotion(p, solids, text, solid, si, tex, ti, nil); e != nil {
		t.Fatal(e)
	}
	first := f.Canvas().Render()
	pixels := slices.Clone(f.Canvas().Surface.Pixels)
	if len(first.Dirty) == 0 {
		t.Fatal("first frame not rendered")
	}
	f.RememberRefs()
	if !f.SameRefs() {
		t.Fatal("reference receipt")
	}
	// Invalid admission does not mutate the displayed pixel buffer or ref cache.
	if _, e = f.DrawMotion(p, []Span{{End: 9}}, text, solid, si, tex, ti, nil); e == nil {
		t.Fatal("accepted out of bounds")
	}
	if _, e = f.DrawMotion(append(p, p[0]), append(solids, solids[0]), append(text, text[0]), solid, si, tex, ti, nil); e == nil {
		t.Fatal("accepted duplicate layers")
	}
	if _, e = f.DrawMotion([]LayerPose{{Node: n, Scale: math.NaN(), Opacity: 1}}, solids, text, solid, si, tex, ti, nil); e == nil {
		t.Fatal("accepted nonfinite pose")
	}
	if !slices.Equal(pixels, f.Canvas().Surface.Pixels) || !f.SameRefs() {
		t.Fatal("invalid input changed presented frame")
	}
	p[0].X = 8
	if _, e = f.DrawMotion(p, solids, text, solid, si, tex, ti, nil); e != nil {
		t.Fatal(e)
	}
	changed := f.Canvas().Render()
	if len(changed.Dirty) == 0 || slices.Equal(pixels, f.Canvas().Surface.Pixels) {
		t.Fatal("moving glyph did not repaint")
	}
	if _, e = f.DrawMotion(p, solids, text, solid, si, tex, ti, nil); e != nil {
		t.Fatal(e)
	}
	if len(f.Canvas().Render().Dirty) != 0 {
		t.Fatal("idle motion changed output")
	}
	f.Canvas().Begin()
	if e = f.DrawRange(true, tex, []Index{4, 5, 6, 4, 6, 7}, 4); e == nil {
		t.Fatal("missing mask accepted")
	}
	if e = f.Draw(false, solid, []Index{0, 2, 1, 0, 2, 3}); e == nil {
		t.Fatal("nonquad accepted")
	}
	if e = f.DrawRange(false, solid, si, -1); e == nil {
		t.Fatal("negative range accepted")
	}
	// Frozen canvas owns immutable masks; resetting prepared refs cannot
	// revoke the old display list being reused by the retained compositor.
	f.Canvas().Begin()
	if e = f.Draw(true, tex, ti); e != nil {
		t.Fatal(e)
	}
	frozen := f.Canvas().Freeze()
	f.ResetRefs()
	if f.SameRefs() {
		t.Fatal("new epoch used previous mask receipt")
	}
	f.Canvas().Begin()
	f.Canvas().AddSpans([]ownraster.PixelSpan{{Rect: image.Rect(0, 0, 32, 24), Color: 0xffffff, Alpha: 255}})
	f.Canvas().AppendFrozen(frozen)
	f.Canvas().Render()
	if f.Canvas().Surface.Pixels[4*32+4] != pixels[4*32+4] {
		t.Fatal("frozen mask lost after reset")
	}
}
