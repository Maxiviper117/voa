package ui

import "testing"

func TestMainAndCrossAxisCenterIcon(t *testing.T) {
	for _, dir := range []string{"flex-row", "flex-col"} {
		icon := Icon("heroicons/folder", "w-5 h-5")
		parent := Box(dir+" items-center justify-center", icon)
		parent.Layout(Rect{X: 10, Y: 20, W: 36, H: 36})
		if icon.Bounds != (Rect{X: 18, Y: 28, W: 20, H: 20}) {
			t.Fatalf("%s: %+v", dir, icon.Bounds)
		}
	}
}
func TestJustificationWithPaddingAndGap(t *testing.T) {
	a, b := Box("w-5 h-5"), Box("w-5 h-5")
	box := Box("flex-row p-2 gap-2 justify-center items-center", a, b)
	box.Layout(Rect{X: 0, Y: 0, W: 100, H: 40})
	if a.Bounds.X != 26 || b.Bounds.X != 54 || a.Bounds.Y != 10 {
		t.Fatalf("center %+v %+v", a.Bounds, b.Bounds)
	}
	grow := Box("flex-1")
	box = Box("flex-row justify-center", a, grow, b)
	box.Layout(Rect{X: 0, Y: 0, W: 100, H: 40})
	if a.Bounds.X != 0 || grow.Bounds.W != 60 || b.Bounds.X != 80 {
		t.Fatal("grow should consume spare space")
	}
}
func TestJustificationLastClassWins(t *testing.T) {
	for _, tc := range []struct {
		classes string
		x       float64
	}{{"justify-between justify-center", 40}, {"justify-center justify-end", 80}, {"justify-end justify-start", 0}} {
		child := Box("w-5 h-5")
		parent := Box("flex-row "+tc.classes, child)
		parent.Layout(Rect{X: 0, Y: 0, W: 100, H: 30})
		if child.Bounds.X != tc.x {
			t.Fatalf("%s %v", tc.classes, child.Bounds)
		}
	}
}
