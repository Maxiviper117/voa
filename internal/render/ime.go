package render

import (
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
)

func (r *Renderer) presentedIME(metrics platform.DisplayMetrics) scene.IMEFocus {
	if r.Tree == nil || r.Tree.IMEKey == "" {
		return scene.IMEFocus{}
	}
	key := r.Tree.IMEKey
	n := r.Tree.Nodes[key]
	rect := metrics.LogicalRect(r.Atlas.IMECaret(n))
	for _, row := range r.Tree.Rows {
		if key == row || strings.HasPrefix(key, row+"/") {
			m := r.motions[row]
			if m.Opacity.Value() <= 0 || m.Scale.Value() <= 0 {
				return scene.IMEFocus{}
			}
			rect = m.bounds(rect, metrics.LogicalRect(r.Tree.Nodes[row].Bounds))
			break
		}
	}
	if n.Clip != nil {
		rect = scene.Intersect(rect, metrics.LogicalRect(*n.Clip))
	}
	w, h := metrics.LogicalSize()
	rect = scene.Intersect(rect, scene.Rect{W: float64(w), H: float64(h)})
	if rect.W <= 0 || rect.H <= 0 {
		return scene.IMEFocus{}
	}
	return scene.IMEFocus{Session: n.IMESession, Generation: n.IMEGeneration, Revision: n.IMERevision, Caret: rect, Surrounding: n.BuildIMESurrounding()}
}
