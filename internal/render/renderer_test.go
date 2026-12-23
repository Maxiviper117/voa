package render

import (
	"testing"

	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/motion"
)

func TestPresentedLayerTracksVisualBounds(t *testing.T) {
	m := newLayer(motion.New())
	root := scene.Rect{X: 10, Y: 20, W: 100, H: 80}
	child := scene.Rect{X: 20, Y: 30, W: 20, H: 10}
	if m.bounds(child, root) != child || m.Opacity.Value() != 1 {
		t.Fatal("layer must start at identity")
	}
	m.X.Set(100)
	m.Y.Set(-20)
	m.Scale.Set(.5)
	b := m.bounds(child, root)
	if b != (scene.Rect{X: 140, Y: 25, W: 10, H: 5}) {
		t.Fatal(b)
	}
	p := Presented{Revision: 7, hits: []hit{{rect: b, binding: scene.Binding{Action: "drag"}}}}
	m.X.Set(200)
	e, ok := p.Event(platform.NativeInput{Kind: 2, X: 145, Y: 27})
	if !ok || e.Revision != 7 || e.Kind != "drag" {
		t.Fatal("lost hit from last presented frame")
	}
	if _, ok := p.Event(platform.NativeInput{Kind: 2, X: 22, Y: 32}); ok {
		t.Fatal("hit stale layout coordinates")
	}
}
