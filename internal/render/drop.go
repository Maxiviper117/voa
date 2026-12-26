package render

import (
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
)

// presentedDrops returns exactly the clipped, visible target regions in paint
// order. Animated rows use the same transforms as hit testing. Native adapters
// get only numeric generations and rectangles, never actor callbacks.
func (r *Renderer) presentedDrops(metrics display.Metrics) []scene.DropZone {
	if r.Tree == nil || len(r.Tree.DropKeys) == 0 {
		return nil
	}

	var out []scene.DropZone
	add := func(n *scene.Node, rect scene.Rect, b scene.Binding) {
		if b.DropID == 0 || !scene.ValidDropFormat(b.DropFormats) {
			return
		}
		if n.Clip != nil {
			rect = scene.Intersect(rect, metrics.LogicalRect(*n.Clip))
		}
		w, h := metrics.LogicalSize()
		rect = scene.Intersect(rect, scene.Rect{W: float64(w), H: float64(h)})
		if rect.W > 0 && rect.H > 0 {
			out = append(out, scene.DropZone{ID: b.DropID, Revision: r.Current.Revision, Formats: b.DropFormats, Bounds: rect})
		}
	}
	rowFor := func(key string) string {
		for _, row := range r.Tree.Rows {
			if key == row || strings.HasPrefix(key, row+"/") {
				return row
			}
		}
		return ""
	}
	for _, key := range r.Tree.DropKeys {
		if rowFor(key) == "" {
			n := r.Tree.Nodes[key]
			add(n, metrics.LogicalRect(n.Bounds), r.Tree.Bindings[key])
		}
	}
	for _, row := range r.Tree.Rows {
		m := r.motions[row]
		if m.Opacity.Value() <= 0 || m.Scale.Value() <= 0 {
			continue
		}
		for _, key := range r.Tree.DropKeys {
			if rowFor(key) == row {
				n := r.Tree.Nodes[key]
				rect := m.bounds(metrics.LogicalRect(n.Bounds), metrics.LogicalRect(r.Tree.Nodes[row].Bounds))
				add(n, rect, r.Tree.Bindings[key])
			}
		}
	}
	return out
}
