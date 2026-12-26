package androidfont

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

type colorFixture struct {
	raster int
	plain  int
}

func (f *colorFixture) Shape(r Request) (Run, error) {
	run := Run{Width: 12, Ascent: 5, Descent: 2, Glyphs: []Glyph{{Face: 1, Glyph: 1}, {Face: colorFace | 2, Glyph: 1, X: 5}}, Carets: []Caret{{Byte: 0}, {Byte: 1, Primary: 5}, {Byte: 5, Primary: 12}}}
	return run, nil
}
func (f *colorFixture) Raster(k MaskKey) (Mask, error) {
	f.raster++
	if k.Face&colorFace == 0 {
		f.plain++
		return DecodeMask(append(words(2, 1, 0, 0), 255, 255))
	}
	return DecodeMask(words(colorFace|2, 1, 0, 0, 0xffdd2200, 0xff000000|k.Foreground))
}

func TestAndroidColorGlyphContract(t *testing.T) {
	report := map[string]int{}
	check := func(k string, v bool) {
		t.Helper()
		if !v {
			t.Fatal(k)
		}
		report[k] = 1
	}
	m, e := DecodeMask(words(colorFace|2, 1, 0, 0, 0xff123456, 0x80004080))
	check("ColorWire", e == nil && m.Pixels.IsColor())
	_, e = DecodeMask(words(colorFace|1, 1, 0, 0, 0x80004081))
	check("NonPremul", e != nil)
	_, e = DecodeMask(words(colorFace|16384, 16384, 0, 0))
	check("Bounded", e != nil)
	_, e = DecodeMask(words(colorFace|2, 1, 0, 0, 0xff000000))
	check("Truncated", e != nil)
	wire := runWire()
	wire[23] = 128
	rr, e := DecodeRun(Request{Text: "A😀ب", Size: 13}, wire)
	check("ColorFace", e == nil && rr.Glyphs[0].Face == colorFace|2)
	wire[20] = 0
	wire[21] = 0
	_, e = DecodeRun(Request{Text: "A😀ب", Size: 13}, wire)
	check("InvalidFace", e != nil)
	f := &colorFixture{}
	cache := NewCache(f)
	fonts := SceneFonts{Cache: cache}
	first, err := fonts.Shape(style.Style{Size: 13, FG: 0x112233}, "A😀")
	if err != nil {
		t.Fatal(err)
	}
	var refs []*rendergeo.MaskEntry
	emit := func(m *rendergeo.MaskEntry, _, _ float64) error { refs = append(refs, m); return nil }
	if err = first.Masks(0, 0, emit); err != nil {
		t.Fatal(err)
	}
	check("MixedRun", len(refs) == 2 && !refs[0].Mask.IsColor() && refs[1].Mask.IsColor())
	old := refs[1]
	plain := refs[0]
	refs = nil
	second, err := fonts.Shape(style.Style{Size: 13, FG: 0x334455}, "A😀")
	if err != nil {
		t.Fatal(err)
	}
	if err = second.Masks(0, 0, emit); err != nil {
		t.Fatal(err)
	}
	check("TintIsolation", refs[0] == plain && refs[1] != old && f.plain == 1)
	_, e = cache.Raster(MaskKey{Face: 1, Size: 13, Foreground: 1})
	check("PlainKey", e != nil)
	painter, e := rendergeo.NewCPUScene(160, 80, fonts)
	if e != nil {
		t.Fatal(e)
	}
	root := scene.Box("bg-white p-2", scene.Text("A😀", "text-lg text-slate-900"))
	if e = painter.Prepare(root, 1); e != nil {
		t.Fatal(e)
	}
	stats, e := painter.Render(nil)
	check("Scene", e == nil && stats.Pixels > 0)
	pix := painter.Frame().Canvas().Surface.Pixels
	found := false
	for _, p := range pix {
		if p == 0xffdd2200 {
			found = true
		}
	}
	check("Intrinsic", found)
	stats, e = painter.Render(nil)
	check("Idle", e == nil && stats.Pixels == 0)
	label := root.Children[0]
	poses := []rendergeo.LayerPose{{Node: label, Scale: 1, Opacity: 1, X: .5, Y: .25}}
	stats, e = painter.Render(poses)
	if e != nil || stats.Pixels == 0 {
		t.Fatal("production motion", stats, e)
	}
	stats, e = painter.Render(poses)
	if e != nil || stats.Pixels != 0 {
		t.Fatal("motion idle", stats, e)
	}
	label.Style.FG = 0x336699
	if e = painter.Prepare(root, 1); e != nil {
		t.Fatal(e)
	}
	stats, e = painter.Render(nil)
	if e != nil || stats.Pixels == 0 {
		t.Fatal("foreground edit", stats, e)
	}
	newColor, intrinsic := false, false
	for _, p := range painter.Frame().Canvas().Surface.Pixels {
		if p == 0xff336699 {
			newColor = true
		}
		if p == 0xffdd2200 {
			intrinsic = true
		}
	}
	if !newColor || !intrinsic {
		t.Fatal("foreground-dependent/intrinsic pixel separation")
	}

	for i := 0; i < 4100; i++ {
		_, e = cache.Raster(MaskKey{Face: colorFace | 2, Glyph: uint32(i), Size: 13})
		if e != nil {
			t.Fatal(e)
		}
	}
	check("Eviction", old.Mask.IsColor() && len(cache.masks) < 4096)
	if dir := os.Getenv("VOA_ANDROID_COLOR_GLYPH_REPORT"); dir != "" {
		data, _ := json.Marshal(report)
		if e = os.WriteFile(filepath.Join(dir, "android-color-glyph.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestColorMaskMismatch(t *testing.T) {
	c := NewCache(&sceneFixture{})
	if _, e := c.Raster(MaskKey{Face: colorFace | 1, Size: 13}); e == nil {
		t.Fatal("color flag accepted alpha payload")
	}
	if len(c.masks) != 0 {
		t.Fatal("failed raster cached")
	}
}
