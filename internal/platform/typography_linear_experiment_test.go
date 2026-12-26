//go:build !android && (linux || (windows && amd64))

package platform

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/scene"
)

// Real native font glyph masks rendered through the existing Voa own painter,
// not post-processing a previously rasterized screenshot.
func linearTextSpecimen(title string) *Node {
	var children []*Node
	label := func(text string, size float64, x, y, w, h float64, class string) {
		n := scene.Text(text, class)
		n.Style.Size = size
		n.Absolute = &Rect{X: x, Y: y, W: w, H: h}
		children = append(children, n)
	}
	box := func(x, y, w, h float64, class string) {
		n := scene.Box(class)
		n.Absolute = &Rect{X: x, Y: y, W: w, H: h}
		children = append(children, n)
	}
	label(title, 22, 20, 10, 380, 36, "font-semibold text-slate-950")
	label("Same font, same outlines and positions", 12, 20, 48, 380, 22, "text-slate-500")
	label("LIGHT THEME", 12, 20, 84, 380, 20, "font-semibold text-slate-500")
	for i, size := range []float64{10, 12, 14, 16} {
		y := float64(110 + i*32)
		label("Invoice #24012 • Northstar Studio", size, 20.25, y, 380, 28, "text-slate-950")
	}
	label("Secondary text • € 1,337.58", 12, 20.75, 240, 380, 28, "text-slate-500")
	box(12, 282, 396, 208, "bg-slate-950 rounded-lg")
	label("DARK THEME", 12, 24, 289, 370, 22, "font-semibold text-slate-400")
	for i, size := range []float64{10, 12, 14, 16} {
		y := float64(315 + i*32)
		label("Invoice #24012 • Northstar Studio", size, 24.25, y, 370, 28, "text-white")
	}
	label("Secondary text • € 1,337.58", 12, 24.75, 450, 370, 28, "text-slate-400")
	label("COLORED TEXT", 12, 20, 501, 380, 20, "font-semibold text-slate-500")
	box(12, 525, 396, 52, "bg-white rounded-lg")
	children[len(children)-1].Style.BG = 0xe0f2fe
	label("Olá, ação • Efficiency and affinity", 14, 24.25, 537, 370, 28, "text-slate-950")
	children[len(children)-1].Style.FG = 0x1d4ed8
	label("Ελληνικά • العربية • 日本語", 14, 20.25, 582, 380, 28, "text-slate-950")
	return scene.Box("bg-white", children...)
}

func saveOwnTextSurface(t *testing.T, path string, s *ownraster.Surface) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(f, s.Image()); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
}

func TestTypographyLinearLightSpecimen(t *testing.T) {
	dir := os.Getenv("VOA_TYPOGRAPHY_LINEAR_CAPTURE")
	if dir == "" {
		t.Skip("VOA_TYPOGRAPHY_LINEAR_CAPTURE=directory")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	const w, h = 420, 620
	win, e := Open("Voa typography blending fixture", w, h)
	if e != nil {
		t.Fatal(e)
	}
	defer win.Close()
	a, e := NewAtlasRenderer(win)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p := NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	panels := make([]*ownraster.Surface, 3)
	titles := []string{"Current byte-space blend", "Linear-light blend", "Linear + adaptive contrast"}
	var commandCounts []int
	for i, title := range titles {
		cmd, e := p.Compile(linearTextSpecimen(title), Rect{W: w, H: h})
		if e != nil {
			t.Fatal(e)
		}
		s := ownraster.New(w, h)
		s.Clear(0xffffff)
		if i == 0 {
			s.Paint(cmd, &p.Corners)
		} else {
			blender := &ownraster.GlyphBlender{}
			if i == 2 {
				blender.Adaptive = true
			}
			s.PaintTypography(cmd, &p.Corners, blender)
		}
		panels[i] = s
		count := 0
		for _, c := range cmd {
			if c.Glyph {
				count++
			}
		}
		commandCounts = append(commandCounts, count)
	}
	combined := ownraster.New(w*len(panels), h)
	for i, s := range panels {
		for y := range h {
			copy(combined.Pixels[y*combined.W+i*w:y*combined.W+(i+1)*w], s.Pixels[y*w:(y+1)*w])
		}
	}
	saveOwnTextSurface(t, filepath.Join(dir, "voa-linear-text-adaptive-comparison.png"), combined)
	// Magnified crops of physical 10–16px text; nearest neighbor means
	// this explicitly shows pixels, not a new high-DPI raster.
	zoom := ownraster.New(2*410*2, 2*156)
	for i := range 2 {
		for y := range zoom.H {
			for x := range 820 {
				zoom.Pixels[y*zoom.W+i*820+x] = panels[i].Pixels[(98+y/2)*w+5+x/2]
			}
		}
	}
	saveOwnTextSurface(t, filepath.Join(dir, "voa-linear-text-detail-2x.png"), zoom)

	// Verify the same frame against direct linear computation without the
	// cached palette, then time interleaved warm frames.
	cmd, e := p.Compile(linearTextSpecimen("Fixed comparison fixture"), Rect{W: w, H: h})
	if e != nil {
		t.Fatal(e)
	}
	type mode struct {
		name    string
		surface *ownraster.Surface
		blender *ownraster.GlyphBlender
		times   []time.Duration
	}
	modes := []mode{{"encoded", ownraster.New(w, h), nil, nil}, {"linear-direct", ownraster.New(w, h), nil, nil}, {"linear-cached", ownraster.New(w, h), &ownraster.GlyphBlender{}, nil}}
	for k := range 140 {
		for j := range len(modes) {
			i := (j + k) % len(modes)
			m := &modes[i]
			start := time.Now()
			if i == 0 {
				m.surface.Paint(cmd, &p.Corners)
			} else {
				m.surface.PaintTypography(cmd, &p.Corners, m.blender)
			}
			if k >= 20 {
				m.times = append(m.times, time.Since(start))
			}
		}
		if !slices.Equal(modes[1].surface.Pixels, modes[2].surface.Pixels) {
			t.Fatal("cached linear render differs")
		}
	}
	for _, m := range modes {
		slices.Sort(m.times)
		t.Logf("%s full %dx%d specimen p50=%s p95=%s", m.name, w, h, m.times[59], m.times[113])
	}
	t.Logf("actual glyph commands per panel: %v. All three rendered from the same coverage pipeline; no physical display claim.", commandCounts)
}
