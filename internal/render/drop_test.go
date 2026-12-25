package render

import (
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"testing"
)

func TestPresentedDropGeometry(t *testing.T) {
	tree, e := scene.MountScene(scene.SnapshotNode{Key: "root", Kind: "box", Children: []scene.SnapshotNode{{Key: "base", Kind: "box", Binding: scene.Binding{DropID: 1, DropFormats: scene.DropText}}, {Key: "row", Kind: "box", Binding: scene.Binding{Row: true, DropID: 2, DropFormats: scene.DropFiles}}}}, nil)
	if e != nil {
		t.Fatal(e)
	}
	r := NewRenderer(nil, nil)
	r.Tree = tree
	r.Current.Revision = 7
	r.motions["row"] = newLayer(r.Engine)
	base, row := tree.Nodes["base"], tree.Nodes["row"]
	base.Bounds = scene.Rect{X: 0, Y: 0, W: 200, H: 100}
	clip := scene.Rect{X: 20, Y: 0, W: 80, H: 100}
	base.Clip = &clip
	row.Bounds = scene.Rect{X: 100, Y: 100, W: 100, H: 100}
	r.motions["row"].X.Set(10)
	m := platform.NewDisplayMetrics(400, 300, 400, 300, 2)
	zones := r.presentedDrops(m)
	if len(zones) != 2 || zones[0].ID != 1 || zones[0].Bounds != (scene.Rect{X: 10, Y: 0, W: 40, H: 50}) || zones[1].ID != 2 || zones[1].Bounds.X != 60 || zones[1].Revision != 7 {
		t.Fatal(zones)
	}
	r.motions["row"].Opacity.Set(0)
	if got := r.presentedDrops(m); len(got) != 1 || got[0].ID != 1 {
		t.Fatal("invisible row advertised", got)
	}
}
