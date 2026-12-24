package ui

import (
	"math"

	"github.com/Maxiviper117/voa/internal/scene"
)

// ScrollView creates a vertically scrollable, clipped viewport. Give it a
// bounded height (for example flex-1); content retains its natural height.
func ScrollView(classes string, content *Node) *Node {
	n := Box(classes, content, Box("w-[6px] bg-zinc-300 rounded-full"))
	n.Scrollable = true
	return n
}

func inRect(b Rect, x, y float64) bool {
	return x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H
}

// scrollPath returns the outer-to-inner scroll ancestors of a mounted target.
func scrollPath(n, target *Node) ([]*Node, bool) {
	if n == target {
		return nil, true
	}
	for _, c := range n.Children {
		if path, ok := scrollPath(c, target); ok {
			if n.Scrollable {
				path = append([]*Node{n}, path...)
			}
			return path, true
		}
	}
	return nil, false
}

func clippedHit(root, target *Node, x, y float64) bool {
	path, ok := scrollPath(root, target)
	if !ok || !inRect(target.Bounds, x, y) {
		return false
	}
	for _, n := range path {
		if !inRect(n.InnerBounds(), x, y) {
			return false
		}
	}
	return true
}

// scrollInfo uses the actual presented geometry, including a clamped
// offset after resize, rather than trusting the requested offset.
func scrollInfo(n *Node) (offset, limit float64, ok bool) {
	if !n.Scrollable || len(n.Children) < 1 {
		return 0, 0, false
	}
	v, c := n.InnerBounds(), n.Children[0].Bounds
	if v.H <= 0 || c.H <= 0 {
		return 0, 0, false
	}
	limit = max(0, c.H-v.H)
	return max(0, min(limit, v.Y-c.Y)), limit, true
}

func setScroll(n *Node, offset float64) bool {
	current, limit, ok := scrollInfo(n)
	if !ok || math.IsNaN(offset) || math.IsInf(offset, 0) {
		return false
	}
	next := max(0, min(limit, offset))
	changed := math.Abs(next-current) > 1e-6 || math.Abs(next-n.ScrollY) > 1e-6
	n.ScrollY = next
	return changed
}

func wheelScroll(n *Node, x, y, delta float64) bool {
	if n.Scrollable && !inRect(n.InnerBounds(), x, y) {
		return false
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		if inRect(n.Children[i].Bounds, x, y) && wheelScroll(n.Children[i], x, y, delta) {
			return true
		}
	}
	if current, _, ok := scrollInfo(n); ok {
		return setScroll(n, current+delta)
	}
	return false
}

// Reveal scrolls the nearest enclosing viewports so a target can receive
// keyboard focus without being hidden outside its viewport.
func (f *FocusScope) Reveal(target *Node) bool {
	root, _ := f.active()
	path, ok := scrollPath(root, target)
	if !ok {
		return false
	}
	changed := false
	b := target.Bounds
	for i := len(path) - 1; i >= 0; i-- {
		n := path[i]
		offset, limit, ok := scrollInfo(n)
		if !ok {
			continue
		}
		view := n.InnerBounds()
		next := offset
		if b.Y < view.Y || b.H > view.H {
			next += b.Y - view.Y
		} else if b.Y+b.H > view.Y+view.H {
			next += b.Y + b.H - view.Y - view.H
		}
		next = max(0, min(next, limit))
		if setScroll(n, next) {
			changed = true
		}
		b.Y -= next - offset
		b = scene.Intersect(b, view)
	}
	if changed {
		f.revision++
	}
	return changed
}

// scrollDrag owns capture for a viewport's scrollbar, independently of
// control drags. Its position is recomputed against current presentation.
type scrollDrag struct {
	node *Node
	grab float64
}

func scrollTrack(n *Node, x, y float64) *Node {
	if !inRect(n.Bounds, x, y) {
		return nil
	}
	if n.Scrollable && len(n.Children) > 1 {
		b := n.Children[1].Bounds
		v := n.InnerBounds()
		if b.W > 0 && b.H > 0 && x >= b.X-b.W && inRect(v, x, y) {
			return n
		}
	}
	for i := len(n.Children) - 1; i >= 0; i-- {
		if found := scrollTrack(n.Children[i], x, y); found != nil {
			return found
		}
	}
	return nil
}

func (d *scrollDrag) move(y float64) bool {
	v, t := d.node.InnerBounds(), d.node.Children[1].Bounds
	_, limit, ok := scrollInfo(d.node)
	if !ok || limit <= 0 || v.H <= t.H {
		return false
	}
	return setScroll(d.node, (y-v.Y-min(t.H, d.grab))/(v.H-t.H)*limit)
}
