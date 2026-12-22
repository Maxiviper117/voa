// Package render coordinates retained scenes and native presentation.
package render

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/platform"
	"github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/motion"
	"math"
	"strings"
	"time"
)

// Event carries a targeted action back to the application thread.
type Event = runtime.Event

type hit struct {
	rect    scene.Rect
	binding scene.Binding
}

// Presented records the hit regions and focus of the frame visible to the user.
type Presented struct {
	Revision   uint64
	Focus      scene.KeyRef
	FocusToken uint64
	hits       []hit
}
type rowMotion struct{ x, y *motion.Track }

// Renderer owns the mounted tree, animation tracks and native resources on the render thread.
type Renderer struct {
	Window                    *platform.Window
	Atlas                     *platform.AtlasRenderer
	Engine                    *motion.Engine
	Tree                      *scene.Tree
	Current                   scene.Scene
	Displayed                 Presented
	motions                   map[string]rowMotion
	Reused, Skipped, Disposed int
	DrawableRebuilds          int
}

// NewRenderer binds a window and atlas to a render-thread scene consumer.
func NewRenderer(w *platform.Window, a *platform.AtlasRenderer) *Renderer {
	return &Renderer{Window: w, Atlas: a, Engine: motion.New(), motions: map[string]rowMotion{}}
}

// Apply mounts a scene revision and reconciles retained nodes and motion tracks.
func (r *Renderer) Apply(s scene.Scene) error {
	if s.Revision <= r.Current.Revision {
		return fmt.Errorf("stale scene application")
	}
	if r.Current.Revision > 0 && s.Revision > r.Current.Revision+1 {
		r.Skipped += int(s.Revision - r.Current.Revision - 1)
	}
	type old struct {
		base, visual scene.Rect
		vx, vy       float64
	}
	before := map[string]old{}
	if r.Tree != nil {
		for _, key := range r.Tree.Rows {
			n := r.Tree.Nodes[key]
			m := r.motions[key]
			b := n.Bounds
			before[key] = old{b, scene.Rect{X: b.X + m.x.Value(), Y: b.Y + m.y.Value(), W: b.W, H: b.H}, m.x.Velocity(), m.y.Velocity()}
		}
	}
	next, e := scene.MountScene(s.Root, r.Tree)
	if e != nil {
		return e
	}
	if r.Window.Width != s.Width || r.Window.Height != s.Height {
		if e = r.Atlas.RecreateDrawable(s.Width, s.Height); e != nil {
			return e
		}
		r.DrawableRebuilds++
	}
	if _, e = r.Atlas.PrepareMotionScene(next.Root); e != nil {
		return e
	}
	live := map[string]bool{}
	for _, key := range next.Rows {
		live[key] = true
		m, ok := r.motions[key]
		if !ok {
			m = rowMotion{r.Engine.Track(0), r.Engine.Track(0)}
			r.motions[key] = m
		}
		n := next.Nodes[key]
		if b, ok := before[key]; ok {
			if r.Tree.Nodes[key] != n {
				return fmt.Errorf("retained key rebuilt: %s", key)
			}
			r.Reused++
			if b.base.X != n.Bounds.X || b.base.Y != n.Bounds.Y {
				m.x.Drag(b.visual.X-n.Bounds.X, b.vx)
				m.y.Drag(b.visual.Y-n.Bounds.Y, b.vy)
				m.x.To(0, motion.DefaultSpring)
				m.y.To(0, motion.DefaultSpring)
			}
		}
	}
	for k, m := range r.motions {
		if !live[k] {
			m.x.Dispose()
			m.y.Dispose()
			delete(r.motions, k)
			r.Disposed++
		}
	}
	r.Tree = next
	r.Current = s
	return nil
}

// Advance samples the renderer's animation tracks at the supplied time.
func (r *Renderer) Advance(at time.Duration) { r.Engine.AdvanceTo(at) }

// Present draws the current scene and optionally writes a screenshot.
func (r *Renderer) Present(shot string) (platform.AtlasStats, error) {
	if r.Tree == nil {
		return platform.AtlasStats{}, fmt.Errorf("no scene")
	}
	var poses []platform.LayerPose
	for _, key := range r.Tree.Rows {
		m := r.motions[key]
		poses = append(poses, platform.LayerPose{Node: r.Tree.Nodes[key], X: m.x.Value(), Y: m.y.Value(), Scale: 1, Opacity: 1})
	}
	st, e := r.Atlas.MotionFrame(poses, shot)
	if e != nil {
		return st, e
	}
	// Publish hit geometry only after successful native presentation. Captured pointer
	// positions resolve using the same transforms and z-order as the last frame.
	p := Presented{Revision: r.Current.Revision, Focus: r.Current.Focus, FocusToken: r.Current.FocusToken}
	rowFor := func(key string) string {
		for _, row := range r.Tree.Rows {
			if key == row || strings.HasPrefix(key, row+"/") {
				return row
			}
		}
		return ""
	}
	for key, b := range r.Tree.Bindings {
		if b.Action != "" && rowFor(key) == "" {
			p.hits = append(p.hits, hit{r.Tree.Nodes[key].Bounds, b})
		}
	}
	for _, row := range r.Tree.Rows {
		m := r.motions[row]
		for key, b := range r.Tree.Bindings {
			if b.Action != "" && rowFor(key) == row {
				rect := r.Tree.Nodes[key].Bounds
				rect.X += m.x.Value()
				rect.Y += m.y.Value()
				p.hits = append(p.hits, hit{rect, b})
			}
		}
	}
	r.Displayed = p
	return st, nil
}

// Event targets native input against the frame that was presented.
func (p Presented) Event(e platform.NativeInput) (Event, bool) {
	base := Event{Revision: p.Revision, FocusToken: p.FocusToken}
	switch e.Kind {
	case 2:
		for i := len(p.hits) - 1; i >= 0; i-- {
			h := p.hits[i]
			b := h.rect
			if e.X >= b.X && e.Y >= b.Y && e.X < b.X+b.W && e.Y < b.Y+b.H {
				base.Kind = h.binding.Action
				base.Target = h.binding.Target
				return base, true
			}
		}
	case 4:
		if p.Focus.ID != 0 {
			base.Kind = "text"
			base.Target = p.Focus
			base.Text = e.Text
			return base, true
		}
	case 5:
		if p.Focus.ID != 0 {
			switch e.Key {
			case 8:
				base.Kind = "backspace"
			case 1073741904:
				base.Kind = "left"
			case 1073741903:
				base.Kind = "right"
			default:
				return base, false
			}
			base.Target = p.Focus
			return base, true
		}
	}
	return base, false
}

// Point returns the center of a presented hit region for an ID and action.
func (p Presented) Point(id int, action string) (float64, float64, bool) {
	for _, h := range p.hits {
		if h.binding.Target.ID == id && h.binding.Action == action {
			return h.rect.X + h.rect.W/2, h.rect.Y + h.rect.H/2, true
		}
	}
	return 0, 0, false
}

// Position returns the animated vertical position of a mounted row.
func (r *Renderer) Position(id int) float64 {
	for _, key := range r.Tree.Rows {
		if r.Tree.Bindings[key].Target.ID == id {
			return r.Tree.Nodes[key].Bounds.Y + r.motions[key].y.Value()
		}
	}
	return math.NaN()
}
