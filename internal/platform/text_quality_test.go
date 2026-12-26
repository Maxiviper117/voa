//go:build !android && (linux || (windows && amd64))

package platform

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

func typographySpecimen() *Node {
	label := func(text, class string, x, y, w, h float64) *Node {
		n := scene.Text(text, class)
		n.Absolute = &Rect{X: x, Y: y, W: w, H: h}
		return n
	}
	return scene.Box("bg-white",
		label("Typography / native rendering", "text-3xl text-zinc-950 font-semibold", 32, 18, 780, 52),
		label("Small text • fractional positioning • multilingual shaping", "text-sm text-slate-500", 32, 73, 780, 22),
		label("Aa  office  AVATAR  —  € 1,337.58", "text-4xl text-zinc-950 font-semibold", 32, 105, 780, 72),
		label("Efficiency and affinity. Olá, café — ação.", "text-2xl text-zinc-950", 32, 186, 780, 44),
		label("Invoice #24012 • Northstar Studio • Last updated 10:38", "text-xs text-zinc-950", 32.25, 241, 780, 23),
		label("Invoice #24012 • Northstar Studio • Last updated 10:38", "text-xs text-zinc-950", 32.75, 269, 780, 23),
		label("Invoice #24012 • Northstar Studio • Last updated 10:38", "text-sm text-zinc-950", 32.25, 297, 780, 23),
		label("Invoice #24012 • Northstar Studio • Last updated 10:38", "text-sm text-zinc-950", 32.75, 325, 780, 23),
		label("0123456789 0.12345678 99.9% -38.50", "font-mono text-sm text-zinc-950", 32, 360, 780, 26),
		label("Ελληνικά — עברית — العربية", "text-lg text-zinc-950", 32, 405, 780, 42),
		label("日本語  中文  한국어 — नमस्ते", "text-xl text-zinc-950", 32, 455, 780, 42),
		label("e\u0301 a\u0308  A\u0301\u0327  ﬁ ﬃ  Ω", "text-xl text-zinc-950", 32, 505, 780, 42),
		label("Text in dark mode • eﬃciency / € 1,337.58", "bg-slate-950 text-white text-sm px-3 rounded-lg", 32, 567, 780, 42),
	)
}

func TestTypographySpecimen(t *testing.T) {
	dir := os.Getenv("VOA_TYPE_QUALITY_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_TYPE_QUALITY_CAPTURE")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	w, e := Open("Typography specimen", 850, 640)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	root := typographySpecimen()
	st, e := a.Frame(root, true, filepath.Join(dir, "typography.png"))
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("cold: %+v", st)
	st, e = a.Frame(root, false, filepath.Join(dir, "typography-warm.png"))
	if e != nil {
		t.Fatal(e)
	}
	if st.UploadBytes > 0 {
		t.Fatal("warm text should not upload")
	}
	if e = a.ValidateAtlas(); e != nil {
		t.Fatal(e)
	}
	p := NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	cmds, e := p.CompileLaidOut(root, nil)
	if e != nil {
		t.Fatal(e)
	}
	surface := ownraster.New(850, 640)
	surface.Clear(0xffffff)
	surface.Paint(cmds, &p.Corners)
	fp, e := os.Create(filepath.Join(dir, "typography-own.png"))
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(fp, surface.Image()); e != nil {
		fp.Close()
		t.Fatal(e)
	}
	fp.Close()
	atlasFile, e := os.Open(filepath.Join(dir, "typography.png"))
	if e != nil {
		t.Fatal(e)
	}
	atlasIm, e := png.Decode(atlasFile)
	atlasFile.Close()
	if e != nil {
		t.Fatal(e)
	}
	// Compare the fractional Latin sample. The two blend implementations
	// can round alpha slightly differently; report and constrain per-channel
	// error and mask position rather than requiring unrelated corners exact.
	count, totalError, maxError := 0, 0, 0
	for y := 241; y < 348; y++ {
		for x := 25; x < 450; x++ {
			rr, gg, bb, _ := atlasIm.At(x, y).RGBA()
			op := surface.Pixels[y*surface.W+x]
			for _, pair := range [][2]int{{int(rr >> 8), int((op >> 16) & 255)}, {int(gg >> 8), int((op >> 8) & 255)}, {int(bb >> 8), int(op & 255)}} {
				delta := int(math.Abs(float64(pair[0] - pair[1])))
				maxError = max(maxError, delta)
				totalError += delta
				count++
			}
		}
	}
	t.Logf("small text atlas/own pixel channel mean abs error %.4f, max %d", float64(totalError)/float64(count), maxError)
	// Tightly constrained mean error, including blank pixels; exact position
	// is tested separately below and existing slot pixel oracle must pass.
	if float64(totalError)/float64(count) > 0.8 {
		t.Fatal("unexpected text raster divergence")
	}
}

// Quantify the geometry, independently of host graphics and installed fonts.
func TestTextQuarterPixelPosition(t *testing.T) {
	k := fontKey{size: 12}
	oldMax, newMax := 0., 0.
	for i := -254; i <= 254; i++ {
		x := float64(i) / 53
		key, gx, gy := glyphPosition(k, glyphItem{id: 5, x: x, y: .2}, 0, 17.4)
		got := float64(gx) + float64(key.phase)/4
		oldMax = max(oldMax, math.Abs(x-math.Round(x)))
		newMax = max(newMax, math.Abs(x-got))
		if math.Abs(x-got) > .125 || key.phase > 3 || gy != 18 {
			t.Fatal(x, key, gx, gy)
		}
	}
	t.Logf("509 positive/negative fractional origins: max position error integer %.4f px → quarter-pixel %.4f px", oldMax, newMax)
}

func TestTextCoverageFallbackAndCaret(t *testing.T) {
	if os.Getenv("VOA_TYPE_QUALITY_CAPTURE") == "" {
		t.Skip("set VOA_TYPE_QUALITY_CAPTURE to run native font regression")
	}
	w, e := Open("Font coverage regression", 100, 60)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	defer p.Close()
	k := fontKey{size: 12}
	latin, e := a.shape(k, "AVATAR office")
	if e != nil {
		t.Fatal(e)
	}
	if len(latin.glyphs) >= len("AVATAR office") {
		t.Fatal("ligature lost")
	}
	g := latin.glyphs[0]
	var phases [4][]byte
	sums := [4]int{}
	for i := range phases {
		key := atlasKey{kind: "glyph", size: k.size, glyph: g.id, phase: uint8(i)}
		m, e := p.glyph(key)
		if e != nil || m.mask == nil {
			t.Fatalf("phase %d mask: %v", i, e)
		}
		phases[i] = m.mask.Alpha
		for _, v := range phases[i] {
			sums[i] += int(v)
		}
	}
	if bytes.Equal(phases[0], phases[1]) || bytes.Equal(phases[0], phases[2]) {
		t.Fatal("subpixel phases share an integer mask")
	}
	t.Logf("actual antialias mask coverage sums across 4 phases: %v", sums)
	// Expected coverage change at phases must be subpixel redistributions,
	// not an entire glyph disappearing or being repeatedly rasterized.
	for _, s := range sums {
		if math.Abs(float64(s-sums[0])) > float64(sums[0])*.12 {
			t.Fatalf("unsteady coverage across phases: %v", sums)
		}
	}
	for i := 0; i <= len("AVATAR office"); i++ {
		x := a.glyphCaretX(k, "AVATAR office", latin, i)
		if x < 0 || x > latin.width+.001 {
			t.Fatal("caret outside run", i, x, latin.width)
		}
	}
	run, e := a.shape(fontKey{size: 20}, "العربية")
	if e != nil {
		t.Fatal(e)
	}
	if len(run.glyphs) == 0 || !run.complex {
		t.Fatal("not itemized")
	}
	if run.glyphs[0].cluster <= run.glyphs[len(run.glyphs)-1].cluster {
		t.Fatal("RTL glyph order is logical instead of visual")
	}
	first := a.glyphCaretX(fontKey{size: 20}, "العربية", run, 0)
	end := a.glyphCaretX(fontKey{size: 20}, "العربية", run, 7)
	if first <= end || math.Abs(first-run.width) > .1 || math.Abs(end) > .1 {
		t.Fatalf("RTL caret wrong: %v %v / %v", first, end, run.width)
	}
	// Cloud font installation supplies these scripts. On a different host, a
	// .notdef is a valid last resort when no installed font covers the text.
	for _, sample := range []string{"日本語 中文 한국어", "नमस्ते", "日本語 नमस्ते", "Ελληνικά — עברית — العربية"} {
		run, e := a.shape(fontKey{size: 20}, sample)
		if e != nil {
			t.Fatal(e)
		}
		if !run.complex {
			t.Fatal("complex run not itemized", sample)
		}
		missing := 0
		faces := map[uint32]bool{}
		for _, glyph := range run.glyphs {
			if glyph.id == 0 {
				missing++
			}
			faces[glyph.face] = true
		}
		t.Logf("%q: glyphs %d, font faces %d, missing %d, logical width %.3f, height %.3f", sample, len(run.glyphs), len(faces), missing, run.width, run.height)
		if missing != 0 && os.Getenv("VOA_TYPE_QUALITY_STRICT") != "" {
			t.Fatal("installed fallback was not used", sample)
		}
	}
	large := strings.Repeat("A readable long paragraph. ", 400)
	if _, e := a.shape(k, large); e != nil {
		t.Fatal(e)
	}
	if _, ok := a.runs[fontRunKey{k, large}]; ok {
		t.Fatal("oversized document run retained")
	}
}

func TestTypography2x(t *testing.T) {
	dir := os.Getenv("VOA_TYPE_QUALITY_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_TYPE_QUALITY_CAPTURE")
	}
	w, e := Open("2x text raster", 1100, 300)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	light := scene.Text("Invoice #24012 • Northstar Studio • Last updated 10:38", "text-zinc-950 px-3")
	light.Style.Size = 24
	light.Absolute = &Rect{X: 30.5, Y: 30, W: 1040, H: 52}
	dark := scene.Text("Invoice #24012 • Northstar Studio • Last updated 10:38", "bg-slate-950 text-white px-3 rounded-lg")
	dark.Style.Size = 28
	dark.Absolute = &Rect{X: 30.5, Y: 112, W: 1040, H: 66}
	fallback := scene.Text("Ελληνικά — עברית — العربية — 日本語 — नमस्ते", "text-zinc-950")
	fallback.Style.Size = 28
	fallback.Absolute = &Rect{X: 44.5, Y: 208, W: 1010, H: 66}
	root := scene.Box("bg-white", light, dark, fallback)
	if _, e = a.Frame(root, true, filepath.Join(dir, "typography-2x.png")); e != nil {
		t.Fatal(e)
	}
	// Direct 24/28 physical-pixel raster, not interpolation of a 1x image.
	if a.font(fontKey{size: 24}) == a.font(fontKey{size: 12}) {
		t.Fatal("font size not represented by native scaler")
	}
}

func BenchmarkTypographyWarm(b *testing.B) {
	if os.Getenv("VOA_TYPE_QUALITY_BENCH") == "" {
		b.Skip("set VOA_TYPE_QUALITY_BENCH")
	}
	w, e := Open("Typography benchmark", 850, 640)
	if e != nil {
		b.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		b.Fatal(e)
	}
	defer a.Close()
	root := typographySpecimen()
	samples := [2]string{"Invoice #24012 • Northstar Studio • Last updated 10:38", "Invoice #24013 • Northstar Studio • Last updated 10:39"}
	label := root.Children[4]
	for _, s := range samples {
		label.Label = s
		if _, e = a.Frame(root, true, ""); e != nil {
			b.Fatal(e)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		label.Label = samples[i%2]
		st, e := a.Frame(root, false, "")
		if e != nil || st.UploadBytes != 0 {
			b.Fatal(e, st)
		}
	}
}
func BenchmarkTextColdRows(b *testing.B) {
	if os.Getenv("VOA_TYPE_QUALITY_BENCH") == "" {
		b.Skip("set VOA_TYPE_QUALITY_BENCH")
	}
	w, e := Open("Shape benchmark", 64, 64)
	if e != nil {
		b.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		b.Fatal(e)
	}
	defer a.Close()
	p := newOwnShapePool()
	defer p.close()
	k := fontKey{size: 14}
	var raw []byte
	var scratch []glyphItem
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		raw = append(raw[:0], "Northstar invoice "...)
		raw = strconv.AppendInt(raw, int64(i), 10)
		r, e := p.shapeBorrowed(a, k, "", raw, scratch)
		if e != nil {
			b.Fatal(e)
		}
		scratch = r.glyphs[:0]
	}
}

func TestVariableFontAxes(t *testing.T) {
	dir := os.Getenv("VOA_VARIABLE_FONT_CAPTURE")
	if dir == "" {
		t.Skip("set VOA_VARIABLE_FONT_CAPTURE and register synthetic font with Fontconfig")
	}
	w, e := Open("Variable axis test", 1000, 480)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	a, e := NewAtlasRenderer(w)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	defer p.Close()
	root := scene.Box("bg-white")
	weights := []float64{100, 400, 900}
	widths := []float64{75, 100, 125}
	glyphIDs := map[uint32]bool{}
	faces := map[uint32]bool{}
	measured := make([][]float64, 3)
	ink := make([][]int, 3)
	for i, wght := range weights {
		measured[i] = make([]float64, 3)
		ink[i] = make([]int, 3)
		for j, wdth := range widths {
			node := scene.Text("HAI HAI", "text-zinc-950")
			node.Style.Size = 48.5
			node.Style, e = node.Style.WithVariableFont("Voa Variable Probe", style.FontAxis{Tag: "wght", Value: wght}, style.FontAxis{Tag: "wdth", Value: wdth})
			if e != nil {
				t.Fatal(e)
			}
			node.Absolute = &Rect{X: float64(15 + 330*j), Y: float64(15 + 150*i), W: 320, H: 118}
			root.Children = append(root.Children, node)
			k := fontKeyFor(node.Style)
			run, e := a.shape(k, node.Label)
			if e != nil {
				t.Fatal(e)
			}
			if !run.complex || len(run.glyphs) == 0 || run.glyphs[0].id == 0 {
				t.Fatal("variable face did not shape")
			}
			g := run.glyphs[0]
			glyphIDs[g.id] = true
			faces[g.face] = true
			key, _, _ := glyphPosition(k, g, 0, 0)
			m, e := p.glyph(key)
			if e != nil || m.mask == nil {
				t.Fatal(e)
			}
			for _, v := range m.mask.Alpha {
				ink[i][j] += int(v)
			}
			measured[i][j] = run.width
		}
	}
	if len(glyphIDs) != 1 || len(faces) != 9 {
		t.Fatalf("expected same glyph ID in 9 separate native font instances: gids=%v faces=%v", glyphIDs, faces)
	}
	for i := range measured {
		if measured[i][0] >= measured[i][1] || measured[i][1] >= measured[i][2] {
			t.Fatal("width axis did not change metrics", measured)
		}
	}
	for j := range widths {
		if ink[0][j] >= ink[1][j] || ink[1][j] >= ink[2][j] {
			t.Fatal("weight axis did not change rendered coverage", ink)
		}
	}
	t.Logf("nine font instances, one glyph id, measured widths %v, actual H mask ink %v", measured, ink)
	if _, e = a.Frame(root, true, filepath.Join(dir, "variable-font-axes.png")); e != nil {
		t.Fatal(e)
	}
	if e = a.ValidateAtlas(); e != nil {
		t.Fatal(e)
	}
	st, e := a.Frame(root, false, "")
	if e != nil || st.UploadBytes != 0 {
		t.Fatal("variable atlas cache did not reuse", e, st)
	}
	for i := range root.Children {
		node := root.Children[i]
		want := math.Ceil(measured[i/3][i%3]) + 3
		if node.MeasuredWidth != want {
			t.Fatalf("variable font measure and shape diverged: %v != %v", node.MeasuredWidth, want)
		}
	}
}
