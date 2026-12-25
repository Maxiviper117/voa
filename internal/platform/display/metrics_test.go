package display

import "testing"

func TestPortableMetrics(t *testing.T) {
	// Android physical coordinates (1080x1920, Android density 420 dpi).
	a := NewMetrics(1080, 1920, 1080, 1920, 2.625)
	w, h := a.LogicalSize()
	if w != 411 || h != 731 {
		t.Fatal(w, h)
	}
	x, y := a.NativeToLogical(262.5, 525)
	if x != 100 || y != 200 {
		t.Fatal(x, y)
	}
	x, y = a.LogicalToNative(x, y)
	if x != 262.5 || y != 525 {
		t.Fatal(x, y)
	}
	// Points-based Cocoa / high-DPI desktop input: native event coords
	// are already DIP when drawable is double native size.
	c := NewMetrics(800, 600, 1600, 1200, 2)
	x, y = c.NativeToLogical(100, 200)
	if x != 100 || y != 200 {
		t.Fatal(x, y)
	}
}
