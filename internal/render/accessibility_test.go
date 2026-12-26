package render

import (
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/scene"
	"testing"
)

func TestPresentedAccessibilityGeometry(t *testing.T) {
	tree, e := scene.MountScene(scene.SnapshotNode{Key: "root", Kind: "box", Children: []scene.SnapshotNode{
		{Key: "base", Kind: "box", Binding: scene.Binding{Accessible: scene.AccessibleControl{ID: 1, Name: "Switch", Checked: true}}},
		{Key: "row", Kind: "box", Binding: scene.Binding{Row: true, Accessible: scene.AccessibleControl{ID: 2, Name: "Moving", Disabled: true}}},
		{Key: "private", Kind: "input", Label: "secret"},
	}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	r := NewHostedRenderer(nil, nil)
	r.Tree = tree
	r.Current.Revision = 7
	r.motions["row"] = newLayer(r.Engine)
	base, row := tree.Nodes["base"], tree.Nodes["row"]
	base.Bounds = scene.Rect{X: 0, Y: 0, W: 200, H: 100}
	clip := scene.Rect{X: 20, Y: 0, W: 80, H: 100}
	base.Clip = &clip
	row.Bounds = scene.Rect{X: 350, Y: 100, W: 100, H: 100}
	r.motions["row"].X.Set(10)
	metrics := display.NewMetrics(400, 300, 400, 300, 2)
	f := r.presentedAccessibility(metrics)
	if len(f.Nodes) != 2 || f.Revision != 7 || f.Nodes[0].Bounds != (scene.Rect{X: 20, Y: 0, W: 80, H: 100}) || f.Nodes[1].Bounds != (scene.Rect{X: 370, Y: 100, W: 30, H: 100}) || !f.Nodes[0].Checked || !f.Nodes[1].Disabled {
		t.Fatal(f)
	}
	r.motions["row"].Opacity.Set(0)
	if f = r.presentedAccessibility(metrics); len(f.Nodes) != 1 || f.Nodes[0].ID != 1 {
		t.Fatal(f)
	}
}
