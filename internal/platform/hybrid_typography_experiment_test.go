//go:build !android && (linux || (windows && amd64)) && !sdl3gpu

package platform

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/glyphatlas"
	"github.com/Maxiviper117/voa/internal/ownraster"
)

func TestHybridTypographyScene(t *testing.T) {
	dir := os.Getenv("VOA_HYBRID_TYPOGRAPHY_CAPTURE")
	if dir == "" {
		t.Skip("VOA_HYBRID_TYPOGRAPHY_CAPTURE=directory")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	const w, h = 420, 620
	win, e := Open("Hybrid typography experiment", w, h)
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
	hybrid, e := NewHybridTypographyPainter(p, glyphatlas.Config{Width: 256, Height: 256, MaxPages: 4, Padding: 1, MaxEmpty: 128})
	if e != nil {
		t.Fatal(e)
	}
	var panels [3]*ownraster.Surface
	titles := []string{"Current byte-space blend", "Linear-light blend", "Hybrid text engine"}
	for i, title := range titles {
		s := ownraster.New(w, h)
		s.Clear(0xffffff)
		root := linearTextSpecimen(title)
		if i < 2 {
			cmd, e := p.Compile(root, Rect{W: w, H: h})
			if e != nil {
				t.Fatal(e)
			}
			if i == 0 {
				s.Paint(cmd, &p.Corners)
			} else {
				s.PaintTypography(cmd, &p.Corners, &ownraster.GlyphBlender{})
			}
		} else {
			st, e := hybrid.Render(s, root, HybridTypographyOptions{Background: 0xffffff, Contrast: true, StemDarkening: .18})
			if e != nil {
				t.Fatal(e)
			}
			if st.Adaptive.Darkened == 0 || st.Paged.Glyphs == 0 || st.Adaptive.LCD != 0 {
				t.Fatal("hybrid did not select expected gray/darkened/paged routes", st)
			}
			t.Logf("actual hybrid specimen: %d paged glyphs / %d physically darkened / %d gray adaptive / %d LCD; R8 bytes=%d", st.Paged.Glyphs, st.Adaptive.Darkened, st.Adaptive.Gray, st.Adaptive.LCD, st.Paged.Cache.Bytes)
		}
		panels[i] = s
	}
	combined := ownraster.New(w*3, h)
	for i, s := range panels {
		for y := range h {
			copy(combined.Pixels[y*combined.W+i*w:y*combined.W+(i+1)*w], s.Pixels[y*w:(y+1)*w])
		}
	}
	saveOwnTextSurface(t, filepath.Join(dir, "voa-hybrid-text-comparison.png"), combined)
	// Actual software-native surface presentation for the hybrid frame.
	target, e := OpenOwnWindowSurface(w, h)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	if _, e = target.Present(panels[2], []image.Rectangle{image.Rect(0, 0, w, h)}); e != nil {
		t.Fatal(e)
	}
	if e = target.Verify(panels[2]); e != nil {
		t.Fatal(e)
	}

	// With darkening/contrast/LCD disabled, the paged hybrid path must
	// produce exactly the direct color-correct reference for the same scene.
	ref := ownraster.New(w, h)
	cmd, e := p.Compile(linearTextSpecimen("Reference"), Rect{W: w, H: h})
	if e != nil {
		t.Fatal(e)
	}
	ref.PaintTypography(cmd, &p.Corners, &ownraster.GlyphBlender{})
	got := ownraster.New(w, h)
	root := linearTextSpecimen("Reference")
	if _, e = hybrid.Render(got, root, HybridTypographyOptions{Background: 0xffffff}); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(ref.Pixels, got.Pixels) {
		diffs := 0
		for i, v := range ref.Pixels {
			if got.Pixels[i] != v {
				diffs++
			}
		}
		t.Fatalf("paged linear scene differs from direct painter at %d pixels", diffs)
	}
	var timings []time.Duration
	for k := range 100 {
		start := time.Now()
		st, e := hybrid.RenderLaidOut(got, root, HybridTypographyOptions{Background: 0xffffff, Contrast: true, StemDarkening: .18})
		timing := time.Since(start)
		if e != nil || st.Paged.Glyphs == 0 || st.Adaptive.Darkened == 0 {
			t.Fatal(st, e)
		}
		if k >= 20 {
			timings = append(timings, timing)
		}
	}
	if e = hybrid.ValidateAtlas(); e != nil {
		t.Fatal(e)
	}
	slices.Sort(timings)
	t.Logf("80 warm combined hybrid frames p50=%s p95=%s; exact pure paged reference and actual native RGB verified; no physical monitor claim", timings[39], timings[75])
}

func TestHybridTypographyDPIAndFontEpoch(t *testing.T) {
	dir := os.Getenv("VOA_HYBRID_TYPOGRAPHY_CAPTURE")
	if dir == "" {
		t.Skip("VOA_HYBRID_TYPOGRAPHY_CAPTURE=directory")
	}
	const w, h = 420, 620
	win, a, e := OpenRenderer("Hybrid DPI generation fixture", w, h, Auto)
	if e != nil {
		t.Fatal(e)
	}
	defer win.Close()
	defer a.Close()
	p := NewOwnPainter(a)
	p.EnablePooledShaping()
	defer p.Close()
	hybrid, e := NewHybridTypographyPainter(p, glyphatlas.Config{Width: 256, Height: 256, MaxPages: 4, Padding: 1, MaxEmpty: 128})
	if e != nil {
		t.Fatal(e)
	}
	root := linearTextSpecimen("Hybrid DPI fixture")
	var first []uint32
	for j, scale := range []float64{1, 1.25, 1.5, 2, 1} {
		oldEpoch := a.fontEpoch
		if j > 0 {
			if e = win.SetDisplayScaleFixture(scale); e != nil {
				t.Fatal(e)
			}
			if e = a.checkDrawable(); e != nil {
				t.Fatal(e)
			}
			if a.fontEpoch == oldEpoch || a.fontEpoch == 0 {
				t.Fatal("font-service generation failed to advance")
			}
		}
		s := ownraster.New(win.Width, win.Height)
		st, e := hybrid.Render(s, root, HybridTypographyOptions{Background: 0xffffff, Contrast: true, StemDarkening: .18})
		if e != nil {
			t.Fatal(e)
		}
		if p.fontEpoch != a.fontEpoch || hybrid.paged.fontEpoch != a.fontEpoch || hybrid.adaptive.fontEpoch != a.fontEpoch {
			t.Fatal("stale font-dependent cache")
		}
		if w0, h0 := win.Metrics().LogicalSize(); w0 != w || h0 != h {
			t.Fatal("logical viewport changed", w0, h0)
		}
		if j == 0 {
			first = slices.Clone(s.Pixels)
		}
		if j == 4 && !slices.Equal(first, s.Pixels) {
			t.Fatal("bitmap changed returning to 100% font generation")
		}
		if e = hybrid.ValidateAtlas(); e != nil {
			t.Fatal(e)
		}
		t.Logf("hybrid DPI %.2f: physical=%dx%d epoch=%d paged=%d darkened=%d gray adaptive=%d, R8 storage=%d", scale, win.Width, win.Height, a.fontEpoch, st.Paged.Glyphs, st.Adaptive.Darkened, st.Adaptive.Gray, st.Paged.Cache.Bytes)
		if j == 3 {
			saveOwnTextSurface(t, filepath.Join(dir, "voa-hybrid-200pct.png"), s)
		}
	}
}
