//go:build !android && (linux || (windows && amd64))

package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
)

// Desktop font-provider adapter only: both canvases paint with production
// Voa geometry and retained CPU commands. Actual Cairo/Pango/SVG masks
// provide a pixel-exact cross-compiler oracle, not mocked text.
type desktopSceneFonts struct{ a *AtlasRenderer }

func (f desktopSceneFonts) Shape(s style.Style, label string) (rendergeo.TextRun, error) {
	k := fontKeyFor(s)
	r, e := f.a.shape(k, label)
	if e != nil {
		return rendergeo.TextRun{}, e
	}
	out := rendergeo.TextRun{Width: r.width, Height: r.height, BaselineOffset: r.baselineOffset}
	out.CaretX = func(i int) float64 { return f.a.glyphCaretX(k, label, r, i) }
	out.Masks = func(x, base float64, emit func(*rendergeo.MaskEntry, float64, float64) error) error {
		for _, g := range r.glyphs {
			key, gx, gy := glyphPosition(k, g, x, base)
			m, e := f.a.get(key)
			if e != nil {
				return e
			}
			if m.cpu != nil {
				if e = emit(m.cpu, float64(gx+m.left), float64(gy+m.top)); e != nil {
					return e
				}
			}
		}
		return nil
	}
	return out, nil
}
func (f desktopSceneFonts) Icon(name string, size int) (*rendergeo.MaskEntry, error) {
	m, e := f.a.get(atlasKey{kind: "icon", name: name, size: float64(size)})
	return m.cpu, e
}
func sharedCPUFixture() (*Node, *Node) {
	title := scene.Text("Voa • ação العربية", "text-xl font-bold text-slate-900")
	button := scene.Button("Save", "bg-indigo-600 text-white rounded-lg h-10 px-4", nil)
	input := scene.MakeNode("input", "A😀BC", "bg-white border rounded-md text-lg text-slate-900 h-10 px-2")
	input.Caret = 2
	input.SelectionStart = 1
	input.SelectionEnd = 2
	input.IMEGeneration = 1
	input.IMEPreedit = &scene.IMEPreedit{Text: "é", CursorBegin: 0, CursorEnd: 2}
	icon := scene.MakeNode("icon", "lucide/zap", "text-indigo-600 size-6")
	card := scene.Box("bg-white rounded-xl border p-4 gap-2", title, input, scene.Box("flex-row gap-2", button, icon))
	card.Absolute = &Rect{X: 12.25, Y: 16, W: 220, H: 174}
	root := scene.Box("bg-zinc-100", card, scene.Text("Other", "text-slate-800"))
	return root, card
}
func TestPortableCPUSceneParity(t *testing.T) {
	w, a, e := OpenCPUFixture(280, 220)
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	defer a.Close()
	r1, card1 := sharedCPUFixture()
	r2, card2 := sharedCPUFixture()
	portable, e := rendergeo.NewCPUScene(w.Width, w.Height, desktopSceneFonts{a})
	if e != nil {
		t.Fatal(e)
	}
	exact, damage, stable := 0, 0, 0
	for _, scale := range []float64{1, 1.5, 1} {
		if e = w.SetDisplayScaleFixture(scale); e != nil {
			t.Fatal(e)
		}
		if _, e = a.PrepareMotionScene(r1); e != nil {
			t.Fatal(e)
		}
		metrics := w.Metrics()
		if e = portable.Resize(metrics.PixelWidth, metrics.PixelHeight); e != nil {
			t.Fatal(e)
		}
		if e = portable.Prepare(r2, scale); e != nil {
			t.Fatal(e)
		}
		if r1.Bounds != r2.Bounds || card1.Bounds != card2.Bounds || card1.Style != card2.Style {
			t.Fatal("DPI/layout diverged")
		}
		for _, p := range []LayerPose{{Node: card1, Scale: 1, Opacity: 1}, {Node: card1, X: 4.75, Y: 5.25, Scale: .9, Angle: .07, Opacity: .78, Logical: true}, {Node: card1, X: 9, Y: 5, Scale: 1, Opacity: .85}, {Node: card1, X: 9, Y: 5, Scale: 1, Opacity: .85}} {
			if _, e = a.MotionFrame([]LayerPose{p}, ""); e != nil {
				t.Fatal(e)
			}
			p.Node = card2
			st, e := portable.Render([]rendergeo.LayerPose{p})
			if e != nil {
				t.Fatal(e)
			}
			expected, got := a.own.Canvas().Surface, portable.Frame().Canvas().Surface
			if expected.W != got.W || expected.H != got.H || !slices.Equal(expected.Pixels, got.Pixels) {
				for i, v := range expected.Pixels {
					if i >= len(got.Pixels) || v != got.Pixels[i] {
						t.Fatalf("pixel %d scale %v: desktop %x portable %x", i, scale, v, got.Pixels[i])
					}
				}
				t.Fatal("different CPU framebuffer")
			}
			exact++
			if len(st.Dirty) > 0 {
				damage++
			}
			if len(st.Dirty) == 0 {
				stable++
			}
		}
	}
	if exact != 12 || stable != 3 || damage != 9 {
		t.Fatalf("frames %d dirty %d stable %d", exact, damage, stable)
	}
	if r1.Children[0].Children[1].Label != "A😀BC" || r2.Children[0].Children[1].Label != "A😀BC" {
		t.Fatal("preedit changed committed text")
	}
	// Output an explicit measured acceptance report consumed by AgNesse.
	report := map[string]int{"ExactFrames": exact, "ChangedFrames": damage, "IdleFrames": stable, "DPI": 3, "Semantic": 1}
	if dir := os.Getenv("VOA_CPU_SCENE_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e = os.WriteFile(filepath.Join(dir, "cpu-scene.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%+v", report)
}
