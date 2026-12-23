package behavior

import (
	"fmt"
	"math"
)

// Viewport is an affine screen=world*scale+translation camera; origin is
// expressed in screen pixels. Mutations preserve the chosen zoom anchor.
type Viewport struct {
	Translation               Point
	Scale, MinScale, MaxScale float64
}

// CreateViewport creates a canvas transform with bounded zoom.
func CreateViewport(minScale, maxScale, initial float64) *Viewport {
	if !canvasFinite(minScale) || minScale <= 0 {
		minScale = .1
	}
	if !canvasFinite(maxScale) || maxScale < minScale {
		maxScale = math.Max(10, minScale)
	}
	if !canvasFinite(initial) || initial <= 0 {
		initial = 1
	}
	return &Viewport{Scale: Clamp(initial, minScale, maxScale), MinScale: minScale, MaxScale: maxScale}
}
func canvasFinite(v float64) bool    { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func canvasFinitePoint(v Point) bool { return canvasFinite(v.X) && canvasFinite(v.Y) }

// WorldToScreen applies the current scale and translation to a canvas point.
func (v *Viewport) WorldToScreen(p Point) Point {
	return Point{p.X*v.Scale + v.Translation.X, p.Y*v.Scale + v.Translation.Y}
}

// ScreenToWorld maps a display point back to canvas coordinates.
func (v *Viewport) ScreenToWorld(p Point) Point {
	if v.Scale <= 0 || !canvasFinite(v.Scale) {
		return Point{}
	}
	return Point{(p.X - v.Translation.X) / v.Scale, (p.Y - v.Translation.Y) / v.Scale}
}

// PanBy shifts the viewport by a screen-space delta.
func (v *Viewport) PanBy(delta Point) bool {
	if !canvasFinitePoint(delta) {
		return false
	}
	next := Point{v.Translation.X + delta.X, v.Translation.Y + delta.Y}
	if !canvasFinitePoint(next) {
		return false
	}
	v.Translation = next
	return true
}

// ZoomAt changes scale while keeping the world point under screen fixed.
func (v *Viewport) ZoomAt(screen Point, scale float64) bool {
	if !canvasFinitePoint(screen) || !canvasFinite(scale) || scale <= 0 || !canvasFinite(v.Scale) || v.Scale <= 0 || v.MinScale <= 0 || v.MaxScale < v.MinScale {
		return false
	}
	world := v.ScreenToWorld(screen)
	scale = Clamp(scale, v.MinScale, v.MaxScale)
	next := Point{screen.X - world.X*scale, screen.Y - world.Y*scale}
	if !canvasFinitePoint(next) {
		return false
	}
	v.Scale, v.Translation = scale, next
	return true
}

// ZoomBy multiplies the current scale about a fixed screen point.
func (v *Viewport) ZoomBy(screen Point, factor float64) bool { return v.ZoomAt(screen, v.Scale*factor) }

// Fit centers the world rectangle within the padded display bounds.
func (v *Viewport) Fit(world, screen Rect, padding float64) bool {
	if !canvasFinite(padding) || padding < 0 || world.W <= 0 || world.H <= 0 || screen.W <= 2*padding || screen.H <= 2*padding || v.MinScale <= 0 || v.MaxScale < v.MinScale {
		return false
	}
	for _, f := range []float64{world.X, world.Y, world.W, world.H, screen.X, screen.Y, screen.W, screen.H} {
		if !canvasFinite(f) {
			return false
		}
	}
	scale := Clamp(math.Min((screen.W-2*padding)/world.W, (screen.H-2*padding)/world.H), v.MinScale, v.MaxScale)
	w, s := world.Center(), screen.Center()
	next := Point{s.X - w.X*scale, s.Y - w.Y*scale}
	if !canvasFinitePoint(next) {
		return false
	}
	v.Scale, v.Translation = scale, next
	return true
}

// VisibleWorld returns the world rectangle covered by the supplied screen bounds.
func (v *Viewport) VisibleWorld(screen Rect) Rect {
	return NormalizeRect(v.ScreenToWorld(Point{screen.X, screen.Y}), v.ScreenToWorld(Point{screen.X + screen.W, screen.Y + screen.H}))
}

// ConnectPort has a stable application key. Allowed can impose domain-specific
// rules (types, direction, acyclicity, capacities) independent of visual order.
type ConnectPort struct {
	Key, Label string
	Position   Point
	Disabled   bool
}

// Connection identifies a directed edge between two ports.
type Connection struct{ From, To string }

// ConnectSource identifies the input method used to start an edge.
type ConnectSource uint8

// A connection can start with a pointer gesture or a keyboard selection.
const (
	ConnectPointer ConnectSource = iota
	ConnectKeyboard
)

// Connect tracks a pending edge and the set of committed port pairs.
type Connect struct {
	ports        map[string]ConnectPort
	order        []string
	edges        map[Connection]struct{}
	Allowed      func(Connection) bool
	From, Target string
	Position     Point
	Source       ConnectSource
}

// CreateConnect registers the available ports and the rule for accepting an edge.
func CreateConnect(ports []ConnectPort, allowed func(Connection) bool) *Connect {
	c := &Connect{edges: map[Connection]struct{}{}, Allowed: allowed}
	c.SetPorts(ports)
	return c
}

// SetPorts validates before publishing identities and cancels gestures whose
// source disappeared. Duplicate/invalid keys are rejected atomically.
func (c *Connect) SetPorts(ports []ConnectPort) bool {
	m := make(map[string]ConnectPort, len(ports))
	order := make([]string, 0, len(ports))
	for _, p := range ports {
		if p.Key == "" || !canvasFinitePoint(p.Position) {
			return false
		}
		if _, ok := m[p.Key]; ok {
			return false
		}
		m[p.Key] = p
		order = append(order, p.Key)
	}
	c.ports, c.order = m, order
	for edge := range c.edges {
		_, a := m[edge.From]
		_, b := m[edge.To]
		if !a || !b {
			delete(c.edges, edge)
		}
	}
	if p, ok := m[c.From]; !ok || p.Disabled {
		c.Cancel()
	} else if !c.can(c.From, c.Target) {
		c.Target = ""
	}
	return true
}

// Active reports whether a source port has been selected.
func (c *Connect) Active() bool { return c.From != "" }
func (c *Connect) can(from, to string) bool {
	a, okA := c.ports[from]
	b, okB := c.ports[to]
	if !okA || !okB || from == to || a.Disabled || b.Disabled {
		return false
	}
	e := Connection{from, to}
	if _, ok := c.edges[e]; ok {
		return false
	}
	return c.Allowed == nil || c.Allowed(e)
}

// Begin starts an edge at the specified source port.
func (c *Connect) Begin(key string, source ConnectSource) bool {
	p, ok := c.ports[key]
	if !ok || p.Disabled {
		return false
	}
	c.From, c.Target, c.Position, c.Source = key, "", p.Position, source
	return true
}

// Move updates a pointer preview and chooses the closest eligible target within
// radius. Ties resolve by stable input order, not map iteration.
func (c *Connect) Move(point Point, radius float64) bool {
	if !c.Active() || c.Source != ConnectPointer || !canvasFinitePoint(point) || !canvasFinite(radius) || radius < 0 {
		return false
	}
	c.Position = point
	c.Target = ""
	best := radius
	for _, key := range c.order {
		if !c.can(c.From, key) {
			continue
		}
		p := c.ports[key]
		d := math.Hypot(point.X-p.Position.X, point.Y-p.Position.Y)
		if d <= best && (c.Target == "" || d < best) {
			c.Target = key
			best = d
		}
	}
	return true
}

// Highlight selects a candidate destination for the active edge.
func (c *Connect) Highlight(key string) bool {
	if !c.Active() || !c.can(c.From, key) {
		return false
	}
	c.Target = key
	c.Position = c.ports[key].Position
	return true
}

// Step moves keyboard focus over valid targets, skipping disabled/forbidden ports.
func (c *Connect) Step(delta int, wrap bool) bool {
	if !c.Active() || c.Source != ConnectKeyboard || delta == 0 {
		return false
	}
	keys := make([]string, 0, len(c.order))
	for _, k := range c.order {
		if c.can(c.From, k) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return false
	}
	i := -1
	for j, k := range keys {
		if k == c.Target {
			i = j
			break
		}
	}
	if i < 0 {
		if delta > 0 {
			i = 0
		} else {
			i = len(keys) - 1
		}
	} else if wrap {
		i = ((i+delta)%len(keys) + len(keys)) % len(keys)
	} else {
		i = int(Clamp(float64(i+delta), 0, float64(len(keys)-1)))
	}
	return c.Highlight(keys[i])
}

// Commit adds the pending edge if the selected pair is valid.
func (c *Connect) Commit() (Connection, bool) {
	e := Connection{c.From, c.Target}
	if !c.can(e.From, e.To) {
		return Connection{}, false
	}
	c.edges[e] = struct{}{}
	c.Cancel()
	return e, true
}

// Cancel clears the pending endpoints without removing committed edges.
func (c *Connect) Cancel() { c.From, c.Target = "", ""; c.Position = Point{} }

// Remove deletes a committed edge and reports whether it existed.
func (c *Connect) Remove(e Connection) bool {
	if _, ok := c.edges[e]; !ok {
		return false
	}
	delete(c.edges, e)
	return true
}

// Has reports whether the directed edge is already present.
func (c *Connect) Has(e Connection) bool { _, ok := c.edges[e]; return ok }

// Connections returns the committed port pairs.
func (c *Connect) Connections() []Connection {
	out := make([]Connection, 0, len(c.edges))
	for _, a := range c.order {
		for _, b := range c.order {
			e := Connection{a, b}
			if c.Has(e) {
				out = append(out, e)
			}
		}
	}
	return out
}

// ConnectMessage formats an announcement for an action between two ports.
func ConnectMessage(action, from, to string) string {
	switch action {
	case "start":
		return fmt.Sprintf("Connecting from %s.", from)
	case "target":
		return fmt.Sprintf("Target %s.", to)
	case "connected":
		return fmt.Sprintf("Connected %s to %s.", from, to)
	case "cancel":
		return "Connection canceled."
	case "removed":
		return fmt.Sprintf("Removed connection from %s to %s.", from, to)
	default:
		return ""
	}
}
