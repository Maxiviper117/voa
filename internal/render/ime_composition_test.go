package render

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
)

type compositionReport struct {
	Visible, SemanticUnchanged, CandidateMoved, Underline, PrivateByDefault, ExplicitSurrounding, HiddenCursor, ClearRestores, SceneValid bool
	ChangedPixels                                                                                                                         int
}

func TestIMECompositionRenderContract(t *testing.T) {
	verifyIMEComposition(t, platform.OpenCPUFixture, true)
}

func verifyIMEComposition(t *testing.T, open func(int, int) (*platform.Window, *platform.AtlasRenderer, error), acceptance bool) {
	t.Helper()
	w, a, err := open(400, 300)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	r := NewRenderer(w, a)
	node := scene.MakeNode("input", "abc", "w-64 h-10 px-3 text-lg bg-white border border-zinc-300")
	node.Caret = 3
	node.SelectionStart = 3
	node.SelectionEnd = 3
	node.IMEGeneration = 2
	node.IMESession = 1
	root := scene.Box("bg-white p-4", node)
	revision := uint64(1)
	dir := t.TempDir()
	draw := func(name string) ([]byte, scene.IMEFocus) {
		t.Helper()
		snap := scene.Scene{Revision: revision, Width: 400, Height: 300, Root: scene.ExportTree(root, nil)}
		revision++
		if err := r.Apply(snap); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name+".png")
		if st, err := AwaitFixtureFrame(w, func() (platform.AtlasStats, error) { return r.Present(path) }); err != nil || st.Deferred {
			t.Fatal(st, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data, r.presentedIME(w.Metrics())
	}
	var report compositionReport
	base, old := draw("baseline")
	if old.Generation != 2 || old.Surrounding != nil {
		t.Fatal(old)
	}
	report.PrivateByDefault = true
	node.IMEPreedit = &scene.IMEPreedit{Text: "日本", CursorBegin: 6, CursorEnd: 6}
	node.AllowIMESurrounding = true
	next, focus := draw("preedit")
	if bytes.Equal(base, next) {
		t.Fatal("preedit didn't render")
	}
	report.Visible = true
	if r.Tree.Root.Children[0].Label != "abc" || node.Label != "abc" {
		t.Fatal("model label changed")
	}
	report.SemanticUnchanged = true
	if focus.Caret.X <= old.Caret.X {
		t.Fatalf("candidate rectangle stale %+v -> %+v", old, focus)
	}
	report.CandidateMoved = true
	if focus.Surrounding == nil || focus.Surrounding.Text != "abc" || focus.Surrounding.Cursor != 3 {
		t.Fatal("preedit leaked to surrounding", focus)
	}
	report.ExplicitSurrounding = true
	// Inspect actual raster pixels. The composition underline sits five
	// device pixels above the input's lower edge.
	bim, e := png.Decode(bytes.NewReader(base))
	if e != nil {
		t.Fatal(e)
	}
	nim, e := png.Decode(bytes.NewReader(next))
	if e != nil {
		t.Fatal(e)
	}
	b := r.Tree.Root.Children[0].Bounds
	for y := nim.Bounds().Min.Y; y < nim.Bounds().Max.Y; y++ {
		for x := nim.Bounds().Min.X; x < nim.Bounds().Max.X; x++ {
			if nim.At(x, y) != bim.At(x, y) {
				report.ChangedPixels++
				if float64(y) >= b.Y+b.H-6 && float64(y) < b.Y+b.H-3 {
					report.Underline = true
				}
			}
		}
	}
	if report.ChangedPixels == 0 || !report.Underline {
		t.Fatal("missing rendered underline", report)
	}
	node.IMEPreedit = &scene.IMEPreedit{Text: "日本", CursorBegin: -1, CursorEnd: -1}
	hidden, hf := draw("hidden")
	if bytes.Equal(hidden, next) || hf.Caret.X != focus.Caret.X {
		t.Fatal("hidden visual caret did not preserve candidate placement")
	}
	report.HiddenCursor = true
	node.IMEPreedit = nil
	cleared, _ := draw("clear")
	if !bytes.Equal(cleared, base) {
		t.Fatal("cleared composition did not restore exact pixels")
	}
	report.ClearRestores = true
	// Mark-only on existing disjoint text keeps the actual caret rectangle,
	// changes the underline pixels, and shares the CPU/Vulkan projection.
	node.IMERevision = 3
	node.IMEPreedit = &scene.IMEPreedit{Anchored: true, MarkOnly: true, AnchorStart: 0, AnchorEnd: 1}
	marked, mf := draw("marked")
	if bytes.Equal(marked, base) || mf.Caret.X != old.Caret.X || mf.Revision != 3 || mf.Surrounding == nil || mf.Surrounding.Text != "abc" {
		t.Fatal("mark-only presentation", mf, old)
	}
	node.IMERevision++
	node.IMEPreedit = &scene.IMEPreedit{Text: "日本", CursorBegin: 6, CursorEnd: 6, Anchored: true, AnchorStart: 0, AnchorEnd: 1}
	anchored, af := draw("anchored")
	if bytes.Equal(anchored, marked) || r.Tree.Root.Children[0].TextPresentation().Text != "日本bc" || af.Revision != 4 || af.Surrounding.Text != "abc" {
		t.Fatal("disjoint preedit presentation", af)
	}
	node.IMERevision++
	node.IMEAcceptedSerial = 12
	node.IMEPreedit = &scene.IMEPreedit{Text: "日本", Anchored: true, AnchorStart: 0, AnchorEnd: 1, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 8, Anchor: 7}}
	external, ef := draw("visual-selection")
	if bytes.Equal(external, anchored) || ef.AcceptedSerial != 12 || ef.Preedit == nil || ef.Caret.X <= af.Caret.X {
		t.Fatal("external projected selection", ef, af)
	}
	ef.Preedit.Text = "detached"
	if node.IMEPreedit.Text != "日本" || r.Tree.Root.Children[0].IMEPreedit.Text != "日本" {
		t.Fatal("receipt aliases scene")
	}
	node.IMERevision++
	node.IMEAcceptedSerial = 13
	node.IMEPreedit = &scene.IMEPreedit{Anchored: true, AnchorStart: 0, AnchorEnd: 1, EmptyComposition: true, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: 0, Anchor: 0}}
	empty, ep := draw("empty-composition")
	if bytes.Equal(empty, base) || ep.AcceptedSerial != 13 || ep.Preedit == nil || !ep.Preedit.EmptyComposition || r.Tree.Root.Children[0].TextPresentation().Text != "bc" || ep.Surrounding.Text != "abc" {
		t.Fatal("empty composing pixels", ep)
	}
	node.IMEPreedit = nil
	restored, _ := draw("range-clear")
	if !bytes.Equal(restored, base) {
		t.Fatal("clear marked region not pixel exact")
	}

	report.SceneValid = r.Tree.IMEKey != ""
	if out := os.Getenv("VOA_IME_COMPOSITION_REPORT"); acceptance && out != "" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(out, "composition.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%+v", report)
}
