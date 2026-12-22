package behavior

import (
	"math"
	"testing"
)

func sameCanvasPoint(a, b Point) bool { return math.Abs(a.X-b.X) < 1e-8 && math.Abs(a.Y-b.Y) < 1e-8 }
func TestViewportZoomAndFit(t *testing.T) {
	v := CreateViewport(.5, 4, 1)
	v.PanBy(Point{20, 30})
	anchor := Point{150, 100}
	world := v.ScreenToWorld(anchor)
	if !v.ZoomAt(anchor, 9) || v.Scale != 4 || !sameCanvasPoint(v.WorldToScreen(world), anchor) {
		t.Fatal("anchor drift", v)
	}
	if v.ZoomAt(anchor, math.NaN()) || v.PanBy(Point{math.Inf(1), 0}) {
		t.Fatal("accepted invalid")
	}
	if !v.Fit(Rect{0, 0, 100, 50}, Rect{0, 0, 300, 300}, 50) {
		t.Fatal("fit")
	}
	if v.Scale != 2 || !sameCanvasPoint(v.WorldToScreen(Point{50, 25}), Point{150, 150}) {
		t.Fatal(v)
	}
	w := v.VisibleWorld(Rect{0, 0, 300, 300})
	if w.W != 150 || w.H != 150 {
		t.Fatal(w)
	}
}
func TestConnectPointerKeyboardAndDisposal(t *testing.T) {
	ports := []ConnectPort{{"a", "A", Point{0, 0}, false}, {"b", "B", Point{50, 0}, true}, {"c", "C", Point{100, 0}, false}, {"d", "D", Point{120, 0}, false}}
	c := CreateConnect(ports, func(e Connection) bool { return e.From == "a" })
	if !c.Begin("a", ConnectPointer) || !c.Move(Point{50, 0}, 8) || c.Target != "" {
		t.Fatal("disabled snap")
	}
	if !c.Move(Point{106, 0}, 40) || c.Target != "c" {
		t.Fatal(c.Target)
	}
	e, ok := c.Commit()
	if !ok || e != (Connection{"a", "c"}) || c.Active() || !c.Has(e) {
		t.Fatal(e, ok)
	}
	if !c.Begin("a", ConnectKeyboard) || !c.Step(1, true) || c.Target != "d" {
		t.Fatal("keyboard skips duplicate")
	}
	if !c.Highlight("d") {
		t.Fatal("highlight")
	}
	invalid := append(append([]ConnectPort{}, ports...), ports[0])
	if c.SetPorts(invalid) || !c.Active() {
		t.Fatal("duplicate update not atomic")
	}
	c.SetPorts(ports[:3])
	if c.Target != "" {
		t.Fatal("stale target")
	}
	if _, ok = c.Commit(); ok {
		t.Fatal("committed stale target")
	}
	c.SetPorts(ports[1:])
	if c.Active() || c.Has(e) {
		t.Fatal("stale source/edge")
	}
	if ConnectMessage("connected", "A", "C") != "Connected A to C." {
		t.Fatal("announcement")
	}
}
