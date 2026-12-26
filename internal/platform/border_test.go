package platform

import (
	"math"
	"testing"
)

func sampleBorder() *Node {
	n := &Node{Bounds: Rect{X: 10.25, Y: 12.5, W: 91, H: 36}}
	n.Style.Border = true
	n.Style.BG = 0xffffff
	n.Style.Radius = 8
	n.Style.BorderWidth = 1
	return n
}

func TestBorderMesh(t *testing.T) {
	a := &AtlasRenderer{solidRanges: map[*Node]vertexSpan{}}
	n := sampleBorder()
	a.shapes(n)
	// Each normal carries two coverage pairs, followed by one fan center.
	end := len(a.solid) - 1
	if end < 16 || end%4 != 0 {
		t.Fatal("invalid strip")
	}
	point := func(i int) (float64, float64) {
		p, q := a.solid[i].Position, a.solid[i+1].Position
		return float64(p.X+q.X) / 2, float64(p.Y+q.Y) / 2
	}
	for i := 0; i < end; i += 4 {
		x, y := point(i)
		u, v := point(i + 2)
		if math.Abs(math.Hypot(x-u, y-v)-1) > 1e-4 {
			t.Fatal("unmatched border normals")
		}
		if i+4 < end {
			x2, y2 := point(i + 4)
			chord := math.Hypot(x-x2, y-y2)
			if chord < 16 && 8-math.Sqrt(64-chord*chord/4) > .051 {
				t.Fatal("corner deviates from circle")
			}
		}
	}
}

func BenchmarkBorderMesh(b *testing.B) {
	a := &AtlasRenderer{solidRanges: map[*Node]vertexSpan{}}
	n := sampleBorder()
	for i := 0; i < b.N; i++ {
		a.solid = a.solid[:0]
		a.solidIndices = a.solidIndices[:0]
		a.shapes(n)
	}
}
