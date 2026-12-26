package androidfont

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

type styledFixture struct {
	requests []Request
	rasters  []MaskKey
	faces    map[string]uint32
	fail     bool
}

func (p *styledFixture) Shape(r Request) (Run, error) {
	p.requests = append(p.requests, r)
	if p.fail {
		return Run{}, fmt.Errorf("native font unavailable")
	}
	key := fmt.Sprintf("%s/%s/%t/%t", r.Family, r.Variations, r.Mono, r.Bold)
	face := p.faces[key]
	if face == 0 {
		face = uint32(len(p.faces) + 1)
		p.faces[key] = face
	}
	var out Run
	out.Ascent = float64(r.Size) * .75
	out.Descent = float64(r.Size) * .25
	for off := 0; off < len(r.Text); {
		_, n := utf8.DecodeRuneInString(r.Text[off:])
		out.Carets = append(out.Carets, Caret{Byte: off, Primary: out.Width, Secondary: out.Width})
		out.Glyphs = append(out.Glyphs, Glyph{Face: face, Glyph: 5, X: out.Width})
		out.Width += float64(r.Size)*.5 + float64(face)
		off += n
	}
	out.Carets = append(out.Carets, Caret{Byte: len(r.Text), Primary: out.Width, Secondary: out.Width})
	return out, nil
}
func (p *styledFixture) Raster(k MaskKey) (Mask, error) {
	p.rasters = append(p.rasters, k)
	a := byte(64 + k.Face%128 + uint32(k.Phase))
	return Mask{Pixels: ownraster.NewMask(3, 4, []byte{a, a, a, a, 255, a, a, 255, a, a, a, a}), Top: -4}, nil
}

func TestAndroidFontStyleContract(t *testing.T) {
	report := map[string]int{}
	check := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Fatal(name)
		}
		report[name] = 1
	}
	s := style.Style{Size: 13.5, FG: 0x172030}
	r, err := requestForStyle(s, "A")
	check("Default", err == nil && r.Family == "" && r.Variations == "" && !r.Mono && r.Size == 13.5)
	s1, e := s.WithVariableFont(" Serif ", style.FontAxis{Tag: "wght", Value: 550}, style.FontAxis{Tag: "wdth", Value: 95})
	if e != nil {
		t.Fatal(e)
	}
	r1, e := requestForStyle(s1, "A")
	check("Canonical", e == nil && r1.Family == "serif" && r1.Variations == "wdth=95,wght=550")
	s2, e := s.WithVariableFont("serif", style.FontAxis{Tag: "wdth", Value: 95}, style.FontAxis{Tag: "wght", Value: 550.00000001})
	if e != nil {
		t.Fatal(e)
	}
	r2, e := requestForStyle(s2, "A")
	check("Float32Equivalent", e == nil && r1 == r2)
	mono, e := requestForStyle(style.Style{Size: 12, FontFamily: "MONOSPACE"}, "A")
	check("Mono", e == nil && mono.Mono && mono.Family == "monospace")
	named, e := requestForStyle(style.Style{Size: 12, FontFamily: "Noto Sans"}, "A")
	check("Named", e == nil && named.Family == "Noto Sans")
	for _, bad := range []style.Style{
		{Size: 12, FontFamily: "\xff"}, {Size: 12, FontFamily: "bad\nname"}, {Size: 12, FontFamily: strings.Repeat("x", 257)},
		{Size: 12, FontVariations: "wght=550"}, {Size: 12, FontFamily: "serif", FontVariations: "wght=NaN"},
		{Size: 12, FontFamily: "serif", FontVariations: "wght=1e100"}, {Size: 12, FontFamily: "serif", FontVariations: "wght=1e-100"},
		{Size: 12, FontFamily: "serif", FontVariations: "wght=550,wght=600"},
		{Size: 12, FontFamily: "serif", FontVariations: "bad!=100"}, {Size: 12, FontFamily: "serif", FontVariations: "wght=4,"},
		{Size: 12, FontFamily: "serif", FontVariations: strings.Repeat("wght=4,", 600)},
		{Size: math.Inf(1), FontFamily: "serif"},
	} {
		if _, e := requestForStyle(bad, "A"); e == nil {
			t.Fatalf("invalid request: %+v", bad)
		}
	}
	check("InvalidRejected", true)
	check("WireCanonical", !(Request{Size: 12, Family: "Serif", Variations: "wght=550,wdth=95"}).Valid() && r1.Valid())
	p := &styledFixture{faces: map[string]uint32{}}
	c := NewCache(p)
	fonts := SceneFonts{Cache: c}
	first, e := fonts.Shape(s1, "A")
	if e != nil {
		t.Fatal(e)
	}
	again, e := fonts.Shape(s2, "A")
	check("RunCache", e == nil && first.Width == again.Width && len(p.requests) == 1 && p.requests[0] == r1)
	thirdStyle, e := s.WithVariableFont("serif", style.FontAxis{Tag: "wdth", Value: 95}, style.FontAxis{Tag: "wght", Value: 650})
	if e != nil {
		t.Fatal(e)
	}
	third, e := fonts.Shape(thirdStyle, "A")
	check("AxisIsolation", e == nil && third.Width != first.Width && len(p.requests) == 2)
	other, e := fonts.Shape(style.Style{Size: 13.5, FontFamily: "sans-serif"}, "A")
	check("FamilyIsolation", e == nil && other.Width != third.Width && len(p.requests) == 3)
	emit := func(run rendergeo.TextRun) (*rendergeo.MaskEntry, error) {
		var m *rendergeo.MaskEntry
		e := run.Masks(.25, 10, func(entry *rendergeo.MaskEntry, x, y float64) error { m = entry; return nil })
		return m, e
	}
	m1, e := emit(first)
	if e != nil {
		t.Fatal(e)
	}
	m2, e := emit(again)
	check("MaskReuse", e == nil && m1 != nil && m1 == m2 && len(p.rasters) == 1 && p.rasters[0].Phase == 1)
	m3, e := emit(third)
	check("FaceIsolation", e == nil && m3 != nil && m1 != m3 && p.rasters[0].Face != p.rasters[1].Face && p.rasters[0].Glyph == p.rasters[1].Glyph)
	p.fail = true
	failStyle := style.Style{Size: 13.5, FontFamily: "Unavailable"}
	_, e = fonts.Shape(failStyle, "A")
	check("Failure", e != nil)
	p.fail = false
	_, e = fonts.Shape(failStyle, "A")
	check("FailureNotCached", e == nil && len(p.requests) == 5)
	before := slices.Clone(m1.Mask.Alpha)
	// Actual shared CPUScene, with controlled font fixture, not an OS font
	// engine. DPI rescales size; family/axis values remain in font units.
	label := scene.Text("A", "text-lg text-slate-900")
	label.Style = s1
	root := scene.Box("bg-white p-4", label)
	painter, e := rendergeo.NewCPUScene(160, 100, fonts)
	if e != nil {
		t.Fatal(e)
	}
	if e = painter.Prepare(root, 2); e != nil {
		t.Fatal(e)
	}
	if _, e = painter.Render(nil); e != nil {
		t.Fatal(e)
	}
	firstPixels := slices.Clone(painter.Frame().Canvas().Surface.Pixels)
	found := false
	for _, q := range p.requests {
		if q.Size == 27 && q.Family == "serif" && q.Variations == r1.Variations {
			found = true
		}
	}
	check("DPI", found && label.Style == s1)
	label.Style = thirdStyle
	if e = painter.Prepare(root, 2); e != nil {
		t.Fatal(e)
	}
	if _, e = painter.Render(nil); e != nil {
		t.Fatal(e)
	}
	check("ScenePixels", !slices.Equal(firstPixels, painter.Frame().Canvas().Surface.Pixels))
	stats, e := painter.Render(nil)
	check("Idle", e == nil && stats.Pixels == 0)
	for i := 0; i < 513; i++ {
		rr := r1
		rr.Text = fmt.Sprint(i)
		if _, e := c.Shape(rr); e != nil {
			t.Fatal(e)
		}
	}
	check("RunEviction", len(c.runs) < 512 && c.runBytes <= 2<<20)
	check("RetainedMask", slices.Equal(before, m1.Mask.Alpha))
	if dir := os.Getenv("VOA_ANDROID_FONT_STYLE_REPORT"); dir != "" {
		data, e := json.Marshal(report)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, "font-style.json"), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func FuzzNormalizeAndroidFont(f *testing.F) {
	f.Add("Serif", "wght=550,wdth=95")
	f.Add("serif", "wght=1e100")
	f.Add("\xff", "bad!=0")
	f.Fuzz(func(t *testing.T, family, axes string) {
		a, b, err := normalizeFont(family, axes)
		if err != nil {
			return
		}
		aa, bb, err := normalizeFont(a, b)
		if err != nil || aa != a || bb != b {
			t.Fatalf("normalization not idempotent")
		}
		if !(Request{Text: "A", Size: 12, Family: a, Variations: b, Mono: a == "monospace"}).Valid() {
			t.Fatal("normalized request not valid")
		}
	})
}
