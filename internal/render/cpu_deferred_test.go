package render

import (
	"testing"

	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
)

func TestCPUDeferredDoesNotPublishHitGeometry(t *testing.T) {
	w, a, err := platform.OpenCPUFixture(400, 300)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	r := NewRenderer(w, a)
	root := scene.Box("bg-white", scene.Button("Old", "w-24 h-10", nil))
	old := root.Children[0]
	s := scene.Scene{Revision: 1, Width: 400, Height: 300, Root: scene.ExportTree(root, map[*scene.Node]scene.Binding{old: {Action: "old"}})}
	if err = r.Apply(s); err != nil {
		t.Fatal(err)
	}
	if st, err := r.Present(""); err != nil || st.Deferred {
		t.Fatal(st, err)
	}
	if r.Displayed.Revision != 1 {
		t.Fatal(r.Displayed.Revision)
	}
	root = scene.Box("bg-white", scene.Button("New", "w-24 h-10", nil))
	newNode := root.Children[0]
	s = scene.Scene{Revision: 2, Width: 400, Height: 300, Root: scene.ExportTree(root, map[*scene.Node]scene.Binding{newNode: {Action: "new"}})}
	if err = r.Apply(s); err != nil {
		t.Fatal(err)
	}
	platform.SetCPUFixtureBlocked(w, true)
	if st, err := r.Present(""); err != nil || !st.Deferred {
		t.Fatal(st, err)
	}
	if r.Displayed.Revision != 1 {
		t.Fatal("published an unpresented scene")
	}
	platform.SetCPUFixtureBlocked(w, false)
	if st, err := r.Present(""); err != nil || st.Deferred {
		t.Fatal(st, err)
	}
	if r.Displayed.Revision != 2 {
		t.Fatal("did not publish recovered frame")
	}
}
