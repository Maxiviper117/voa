package platform

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestDisplayMetricsCoordinateSpaces(t *testing.T) {
	for _, tt := range []struct {
		name           string
		nw, nh, pw, ph int
		scale, want    float64
	}{{"SDL3 Windows physical", 500, 375, 500, 375, 1.25, 1.25}, {"SDL3 density and display scale", 400, 300, 800, 600, 1.5, 1.5}, {"SDL2 points", 400, 300, 500, 375, 0, 1.25}, {"SDL2 rounded odd dimensions", 401, 301, 502, 376, 0, 1.25}, {"invalid reported scale", 400, 300, 400, 300, math.NaN(), 1}} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewDisplayMetrics(tt.nw, tt.nh, tt.pw, tt.ph, tt.scale)
			if m.Scale != tt.want {
				t.Fatal(m)
			}
			x, y := m.NativeToLogical(float64(tt.nw)*.37, float64(tt.nh)*.71)
			if math.Abs(x-float64(tt.pw)*.37/m.Scale) > 1e-10 || math.Abs(y-float64(tt.ph)*.71/m.Scale) > 1e-10 {
				t.Fatal(x, y)
			}
			nx, ny := m.LogicalToNative(x, y)
			if math.Abs(nx-float64(tt.nw)*.37) > 1e-10 || math.Abs(ny-float64(tt.nh)*.71) > 1e-10 {
				t.Fatal(nx, ny)
			}
		})
	}
}
func TestDPIStyleRestoreAndAbsolute(t *testing.T) {
	n := scene.Text("DPI", "text-sm p-2 rounded-md")
	n.Absolute = &Rect{X: 3, Y: 7, W: 100, H: 40}
	root := scene.Box("p-4 gap-2", n)
	before, absolute := n.Style, n.Absolute
	for _, scale := range []float64{1.25, 1.5, 2, 1} {
		restore := withScaledStyles(root, scale)
		if n.Style.Size != before.Size*scale || n.Absolute.W != 100*scale {
			t.Fatalf("scale %g: %+v", scale, n)
		}
		restore()
		if n.Style != before || n.Absolute != absolute {
			t.Fatal("cumulative scaling or mutated authored geometry")
		}
	}
}
func TestNativeDPITransitions(t *testing.T) {
	if os.Getenv("VOA_DPI_NATIVE") == "" {
		t.Skip("requires real SDL software drawable")
	}
	w, a, err := OpenRenderer("DPI software fixtures", 440, 300, Auto)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	w.UseLogicalInput()
	heading := scene.Text("Typography at device scale", "text-2xl text-zinc-950 font-bold")
	title := scene.Text("AV · Office · 13px", "text-zinc-950")
	title.Style.Size = 13
	button := scene.Button("Save changes", "w-40 h-10 bg-blue-600 text-white rounded-md", nil)
	root := scene.Box("bg-white p-4 gap-3", heading, title, scene.Text("Accents: café · São Paulo", "text-sm text-zinc-700"), scene.Text("العربية — हिंदी — Ελληνικά", "text-sm text-zinc-900"), button)
	logicalW, logicalH := w.Metrics().LogicalSize()
	before := title.Style
	original := legacyTestIdentity(w)
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("VOA_DPI_CAPTURE_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	var first image.Image
	for index, scale := range []float64{1, 1.25, 1.5, 2, 1} {
		if err = w.SetDisplayScaleFixture(scale); err != nil {
			t.Fatal(err)
		}
		basename := fmt.Sprintf("dpi-%03d.png", int(scale*100))
		if index == 4 {
			basename = "dpi-100-return.png"
		}
		path := filepath.Join(dir, basename)
		st, err := a.MotionFrame(nil, path)
		if err != nil {
			t.Fatal(scale, err)
		}
		m := w.Metrics()
		lw, lh := m.LogicalSize()
		if lw != logicalW || lh != logicalH || m.Scale != scale || legacyTestIdentity(w) != original {
			t.Fatal("logical viewport changed or window replaced", m, lw, lh)
		}
		if w.Width != int(math.Round(float64(logicalW)*scale)) || w.Height != int(math.Round(float64(logicalH)*scale)) {
			t.Fatal("physical size", m)
		}
		if math.Abs(button.Bounds.W-160*scale) > 1e-8 || math.Abs(button.Bounds.H-40*scale) > 1e-8 || title.Style != before {
			t.Fatal("styles did not rerasterize/restore", button.Bounds, title.Style)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != w.Width || img.Bounds().Dy() != w.Height {
			t.Fatal("PNG dimensions", img.Bounds())
		}
		if err = a.ValidateAtlas(); err != nil {
			t.Fatal(err)
		}
		// Raster keys are in actual physical font pixels, including 16.25
		// at 125%; not an integer-truncated or upscaled 100% glyph.
		glyphs := 0
		for key := range a.entries {
			if key.kind == "glyph" && key.size == 13*scale {
				glyphs++
			}
		}
		if glyphs == 0 {
			t.Fatal("no freshly rasterized glyphs at physical font size", 13*scale)
		}
		if index == 0 {
			first = img
		}
		if index == 4 {
			for y := 0; y < w.Height; y++ {
				for x := 0; x < w.Width; x++ {
					if first.At(x, y) != img.At(x, y) {
						t.Fatalf("round trip pixel changed at %d,%d", x, y)
					}
				}
			}
		}
		logical := m.LogicalRect(button.Bounds)
		x, y := logical.X+logical.W/2, logical.Y+logical.H/2
		in, err := w.InjectControl(ControlInput{Kind: 2, X: x, Y: y})
		if err != nil || math.Abs(in.X-x) > 1 || math.Abs(in.Y-y) > 1 {
			t.Fatal("logical input mismatch", in, err)
		}
		t.Logf("scale=%.2f native=%dx%d pixels=%dx%d logical=%dx%d title bounds=%+v exact %.2fpx glyph keys=%d draw=%+v", scale, m.NativeWidth, m.NativeHeight, w.Width, w.Height, lw, lh, title.Bounds, 13*scale, glyphs, st.Present)
	}
}

func TestNativeDPIChangeWithoutNativeResize(t *testing.T) {
	if os.Getenv("VOA_DPI_NATIVE") == "" {
		t.Skip("requires native SDL")
	}
	w, a, err := OpenRenderer("Scale only", 440, 300, Auto)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	root := scene.Box("bg-white p-4", scene.Text("Scale only", "text-lg"))
	if _, err = a.PrepareMotionScene(root); err != nil {
		t.Fatal(err)
	}
	if _, err = a.MotionFrame(nil, ""); err != nil {
		t.Fatal(err)
	}
	// Some native coordinate systems keep pixel extent unchanged when the
	// display content scale changes. Do not restore a stale app scene size.
	w.fixtureScale = 1.5
	w.metricsDirty = true
	if _, err = a.MotionFrame(nil, ""); err != nil {
		t.Fatal(err)
	}
	m := w.Metrics()
	lw, lh := m.LogicalSize()
	if m.Scale != 1.5 || m.PixelWidth != 440 || m.PixelHeight != 300 || lw != 293 || lh != 200 {
		t.Fatal(m, lw, lh)
	}
	if root.Children[0].Bounds.X != 24 {
		t.Fatal("scale-only layout not rebuilt", root.Children[0].Bounds)
	}
}
