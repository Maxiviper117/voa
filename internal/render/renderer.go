// Package render coordinates retained scenes and native presentation.
package render

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/display"
	"github.com/Maxiviper117/voa/internal/rendergeo"
	"github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/motion"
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

// Layer holds the render-owned tracks of a retained scene element.
type Layer struct {
	X, Y, Scale, Opacity *motion.Track
}

func newLayer(e *motion.Engine) Layer {
	return Layer{e.Track(0), e.Track(0), e.Track(1), e.Track(1)}
}

// Layer returns the tracks for a mounted layer key. Removing the key
// disposes its tracks. An unknown key returns a zero Layer.
func (r *Renderer) Layer(key string) Layer { return r.motions[key] }

func (m Layer) bounds(rect, root scene.Rect) scene.Rect {
	scale := m.Scale.Value()
	cx, cy := root.X+root.W/2, root.Y+root.H/2
	rect.X = cx + (rect.X-cx)*scale + m.X.Value()
	rect.Y = cy + (rect.Y-cy)*scale + m.Y.Value()
	rect.W *= scale
	rect.H *= scale
	return rect
}

// Renderer owns the mounted tree, animation tracks and native resources on the render thread.
type Renderer struct {
	desktopAccess
	window                    nativehost.Window
	painter                   nativehost.Painter
	Engine                    *motion.Engine
	Tree                      *scene.Tree
	Current                   scene.Scene
	Displayed                 Presented
	motions                   map[string]Layer
	Reused, Skipped, Disposed int
	DrawableRebuilds          int
	preparedBytes             int
	cpuAtlasBytes             int
}

// NewHostedRenderer binds the common scene consumer to a native host.
func NewHostedRenderer(w nativehost.Window, a nativehost.Painter) *Renderer {
	if w != nil {
		w.UseLogicalInput()
	}
	return &Renderer{window: w, painter: a, Engine: motion.New(), motions: map[string]Layer{}}
}

// Metrics returns committed drawable metrics without exposing the backend.
func (r *Renderer) Metrics() display.Metrics {
	if r.window == nil {
		return display.NewMetrics(1, 1, 1, 1, 1)
	}
	return r.window.Metrics()
}

// Apply mounts a scene revision and reconciles retained nodes and motion tracks.
func (r *Renderer) Apply(s scene.Scene) error {
	if s.Revision <= r.Current.Revision {
		return fmt.Errorf("stale scene application")
	}
	if r.Current.Revision > 0 && s.Revision > r.Current.Revision+1 {
		r.Skipped += int(s.Revision - r.Current.Revision - 1)
	}
	if err := r.painter.SyncDrawable(); err != nil {
		return err
	}
	oldMetrics := r.Metrics()
	type old struct {
		base, visual scene.Rect
		vx, vy       float64
	}
	before := map[string]old{}
	if r.Tree != nil {
		for _, key := range r.Tree.Rows {
			n := r.Tree.Nodes[key]
			m := r.motions[key]
			b := oldMetrics.LogicalRect(n.Bounds)
			before[key] = old{b, scene.Rect{X: b.X + m.X.Value(), Y: b.Y + m.Y.Value(), W: b.W, H: b.H}, m.X.Velocity(), m.Y.Velocity()}
		}
	}
	next, e := scene.MountScene(s.Root, r.Tree)
	if e != nil {
		return e
	}
	logicalW, logicalH := r.Metrics().LogicalSize()
	if logicalW != s.Width || logicalH != s.Height {
		if e = r.painter.RecreateDrawable(s.Width, s.Height); e != nil {
			return e
		}
		r.DrawableRebuilds++
		s.Width, s.Height = r.Metrics().LogicalSize()
	}
	stats, e := r.painter.PrepareMotionScene(next.Root)
	if e != nil {
		return e
	}
	r.preparedBytes += stats.UploadBytes
	r.cpuAtlasBytes += stats.CPUAtlasBytes
	metrics := r.Metrics()
	s.Width, s.Height = metrics.LogicalSize()
	live := map[string]bool{}
	for _, key := range next.Rows {
		live[key] = true
		m, ok := r.motions[key]
		if !ok {
			m = newLayer(r.Engine)
			r.motions[key] = m
		}
		n := next.Nodes[key]
		if b, ok := before[key]; ok {
			if r.Tree.Nodes[key] != n {
				return fmt.Errorf("retained key rebuilt: %s", key)
			}
			r.Reused++
			base := metrics.LogicalRect(n.Bounds)
			if b.base.X != base.X || b.base.Y != base.Y {
				m.X.Drag(b.visual.X-base.X, b.vx)
				m.Y.Drag(b.visual.Y-base.Y, b.vy)
				m.X.To(0, motion.DefaultSpring)
				m.Y.To(0, motion.DefaultSpring)
			}
		}
	}
	for k, m := range r.motions {
		if !live[k] {
			m.X.Dispose()
			m.Y.Dispose()
			m.Scale.Dispose()
			m.Opacity.Dispose()
			delete(r.motions, k)
			r.Disposed++
		}
	}
	r.Tree = next
	r.Current = s
	return nil
}

// RetireFailedScene discards mutated retained geometry after recoverable
// preparation failure. A later Apply must mount a fresh scene; no stale
// hit regions or motion poses are usable.
func (r *Renderer) RetireFailedScene() {
	for _, m := range r.motions {
		m.X.Dispose()
		m.Y.Dispose()
		m.Scale.Dispose()
		m.Opacity.Dispose()
		r.Disposed++
	}
	clear(r.motions)
	r.Tree = nil
	r.Current = scene.Scene{}
	r.Displayed = Presented{}
}

// PreparationBytes returns cumulative atlas uploads during scene preparation.
func (r *Renderer) PreparationBytes() int { return r.preparedBytes }

// CPUAtlasBytes returns cumulative bytes copied into a CPU atlas during preparation.
func (r *Renderer) CPUAtlasBytes() int { return r.cpuAtlasBytes }

// Advance samples the renderer's animation tracks at the supplied time.
func (r *Renderer) Advance(at time.Duration) { r.Engine.AdvanceTo(at) }

// Present draws the current scene and optionally writes a screenshot.
func (r *Renderer) Present(shot string) (nativehost.AtlasStats, error) {
	if r.Tree == nil {
		return nativehost.AtlasStats{}, fmt.Errorf("no scene")
	}
	var poses []rendergeo.LayerPose
	for _, key := range r.Tree.Rows {
		m := r.motions[key]
		opacity := m.Opacity.Value()
		if alpha := r.Tree.Bindings[key].Opacity; alpha > 0 {
			opacity *= alpha
		}
		poses = append(poses, rendergeo.LayerPose{Node: r.Tree.Nodes[key], X: m.X.Value(), Y: m.Y.Value(), Scale: m.Scale.Value(), Opacity: opacity, Logical: true})
	}
	st, e := r.painter.MotionFrame(poses, shot)
	if e != nil || st.Deferred {
		return st, e
	}
	// Publish hit geometry only after successful native presentation. Captured pointer
	// positions resolve using the same transforms and z-order as the last frame.
	metrics := r.Metrics()
	r.Current.Width, r.Current.Height = metrics.LogicalSize()
	p := Presented{Revision: r.Current.Revision, Focus: r.Current.Focus, FocusToken: r.Current.FocusToken}
	addHit := func(n *scene.Node, rect scene.Rect, b scene.Binding) {
		if n.Clip != nil {
			rect = scene.Intersect(rect, metrics.LogicalRect(*n.Clip))
		}
		if rect.W > 0 && rect.H > 0 {
			p.hits = append(p.hits, hit{rect, b})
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
	for key, b := range r.Tree.Bindings {
		if b.Action != "" && rowFor(key) == "" {
			n := r.Tree.Nodes[key]
			addHit(n, metrics.LogicalRect(n.Bounds), b)
		}
	}
	for _, row := range r.Tree.Rows {
		m := r.motions[row]
		for key, b := range r.Tree.Bindings {
			if b.Action != "" && rowFor(key) == row {
				rect := m.bounds(metrics.LogicalRect(r.Tree.Nodes[key].Bounds), metrics.LogicalRect(r.Tree.Nodes[row].Bounds))
				addHit(r.Tree.Nodes[key], rect, b)
			}
		}
	}
	r.Displayed = p
	if !r.window.SetIMEFocus(r.presentedIME(metrics)) {
		return st, fmt.Errorf("native input method focus rejected")
	}
	if err := r.window.SetDropZones(r.presentedDrops(metrics)); err != nil {
		return st, err
	}
	if sink, ok := r.window.(nativehost.AccessibilityWindow); ok {
		sink.SetAccessibility(r.presentedAccessibility(metrics))
	}
	return st, nil
}

// Event targets native input against the frame that was presented.
func (p Presented) Event(e nativehost.NativeInput) (Event, bool) {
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
		if e.Key == 9 {
			base.Kind = "tab"
			base.Target = p.Focus
			return base, true
		}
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
			return r.Metrics().LogicalRect(r.Tree.Nodes[key].Bounds).Y + r.motions[key].Y.Value()
		}
	}
	return math.NaN()
}
