package androidfont

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"testing"
	"unicode/utf8"
)

// Host-side native provider contract fixture. It intentionally uses a
// deterministic mask, not an Android OS text engine.
type sceneFixture struct{ calls int }

func (f *sceneFixture) Shape(r Request) (Run, error) {
	var out Run
	out.Ascent = float64(r.Size) * .7
	out.Descent = float64(r.Size) * .3
	for i := 0; i < len(r.Text); {
		rr, n := utf8.DecodeRuneInString(r.Text[i:])
		out.Carets = append(out.Carets, Caret{Byte: i, Primary: out.Width, Secondary: out.Width})
		out.Glyphs = append(out.Glyphs, Glyph{Face: 1, Glyph: uint32(rr), X: out.Width})
		out.Width += float64(r.Size) * .5
		i += n
	}
	out.Carets = append(out.Carets, Caret{Byte: len(r.Text), Primary: out.Width, Secondary: out.Width})
	return out, nil
}
func (f *sceneFixture) Raster(k MaskKey) (Mask, error) {
	f.calls++
	return Mask{Pixels: ownraster.NewMask(3, 4, []byte{128, 255, 128, 255, 0, 255, 255, 0, 255, 128, 255, 128}), Top: -4}, nil
}
func TestAndroidNativeSceneAdapter(t *testing.T) {
	provider := &sceneFixture{}
	painter, e := rendergeo.NewCPUScene(440, 600, SceneFonts{Cache: NewCache(provider)})
	if e != nil {
		t.Fatal(e)
	}
	root, card, input := Specimen()
	if e = painter.Prepare(root, 1); e != nil {
		t.Fatal(e)
	}
	poses := []rendergeo.LayerPose{{Node: card, Scale: 1, Opacity: 1}}
	first, e := painter.Render(poses)
	if e != nil || len(first.Dirty) == 0 || provider.calls == 0 {
		t.Fatal(first, e)
	}
	poses[0].X = .25
	poses[0].Y = .75
	next, e := painter.Render(poses)
	if e != nil || len(next.Dirty) == 0 {
		t.Fatal(next, e)
	}
	calls := provider.calls
	idle, e := painter.Render(poses)
	if e != nil || idle.Pixels != 0 || provider.calls != calls {
		t.Fatal(idle, e)
	}
	if input.Label != "A😀BC" || input.TextPresentation().Text != "AéBC" {
		t.Fatal("semantic composition changed")
	}
	if e = painter.Prepare(scene.MakeNode("icon", "unsupported/zap", "size-6"), 1); e == nil {
		t.Fatal("accepted unsupported SVG")
	}
	if _, e = painter.Render(nil); e == nil {
		t.Fatal("presented partial scene after failure")
	}
}
