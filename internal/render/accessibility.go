package render

import (
	"sort"
	"strings"

	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/scene"
)

func (r *Renderer) presentedAccessibility(metrics display.Metrics) scene.AccessibilityFrame {
	frame := scene.AccessibilityFrame{Revision: r.Current.Revision}
	// Deterministic order independent of Go's map iteration.
	keys := make([]string, 0)
	for key, b := range r.Tree.Bindings {
		if b.Accessible.ID != 0 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	// Physical pixel viewport. Rows share exactly the rendered transforms.
	viewport := scene.Rect{W: float64(metrics.PixelWidth), H: float64(metrics.PixelHeight)}
	for _, key := range keys {
		n, b := r.Tree.Nodes[key], r.Tree.Bindings[key]
		rect := n.Bounds
		visible := true
		for _, row := range r.Tree.Rows {
			if key == row || strings.HasPrefix(key, row+"/") {
				m := r.motions[row]
				if m.Scale.Value() <= 0 || m.Opacity.Value() <= 0 {
					visible = false
					break
				}
				logical := m.bounds(metrics.LogicalRect(rect), metrics.LogicalRect(r.Tree.Nodes[row].Bounds))
				rect = scene.Rect{X: logical.X * metrics.Scale, Y: logical.Y * metrics.Scale, W: logical.W * metrics.Scale, H: logical.H * metrics.Scale}
				break
			}
		}
		if !visible {
			continue
		}
		if n.Clip != nil {
			rect = scene.Intersect(rect, *n.Clip)
		}
		rect = scene.Intersect(rect, viewport)
		if rect.W <= 0 || rect.H <= 0 {
			continue
		}
		frame.Nodes = append(frame.Nodes, scene.AccessibleNode{AccessibleControl: b.Accessible, Bounds: rect})
	}
	return frame
}
