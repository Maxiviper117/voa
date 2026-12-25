package render

import (
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"testing"
)

func TestPresentedIMECaret(t *testing.T) {
	t.Setenv("VOA_WINDOW_HOST", "sdl")
	w, a, err := platform.OpenRenderer("IME geometry", 400, 300, platform.CPU)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	r := NewRenderer(w, a)
	root := scene.Box("bg-white", scene.MakeNode("input", "ação 日本語", "w-64 h-10 px-3 text-sm"))
	node := root.Children[0]
	node.Caret = 4
	node.IMESession = 7
	node.IMEGeneration = 8
	// The actual atlas computes the shaped caret, including fractional glyphs.
	snap := scene.Scene{Revision: 1, Width: 400, Height: 300, Root: scene.ExportTree(root, map[*scene.Node]scene.Binding{node: {Key: "editor", Row: true}})}
	if err := r.Apply(snap); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Present(""); err != nil {
		t.Fatal(err)
	}
	m := w.Metrics()
	f := r.presentedIME(m)
	if f.Session != 7 || f.Generation != 8 || f.Caret.W <= 0 || f.Caret.H <= 0 {
		t.Fatal(f)
	}
	r.motions["editor"].X.Set(11)
	shifted := r.presentedIME(m)
	if shifted.Caret.X != f.Caret.X+11 {
		t.Fatalf("candidate didn't follow rendered row: %+v -> %+v", f, shifted)
	}
	r.motions["editor"].Opacity.Set(0)
	if r.presentedIME(m).Generation != 0 {
		t.Fatal("hidden row retains IME context")
	}
	r.motions["editor"].Opacity.Set(1)
	cp := scene.Rect{X: 0, Y: 0, W: 1, H: 1}
	r.Tree.Nodes["editor"].Clip = &cp
	if r.presentedIME(m).Generation != 0 {
		t.Fatal("clipped editor retains IME context")
	}
	// Reject simultaneous active editor contexts in scene mount.
	child := snap.Root.Children[0]
	child.Key = "other"
	child.Style = style.Style{}
	snap.Root.Children = append(snap.Root.Children, child)
	if _, err := scene.MountScene(snap.Root, nil); err == nil {
		t.Fatal("two active input contexts accepted")
	}
}
