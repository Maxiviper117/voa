package main

import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"slices"
	"sync/atomic"
)

// Immutable scene leaves and persistent child vectors are retained separately
// from the platform nodes. The detached existing snapshot is copied at entry.
type expSceneNode struct {
	data     scene.SnapshotNode // Children is always nil
	children expVec[*expSceneNode]
}
type expSnapshot struct {
	root          *expSceneNode
	rev           uint64
	width, height int
	focus         scene.KeyRef
	focusToken    uint64
}

func freezeExp(s scene.Scene) (*expSnapshot, map[string][]int) {
	paths := map[string][]int{}
	var recurse func(scene.SnapshotNode, []int) *expSceneNode
	recurse = func(n scene.SnapshotNode, path []int) *expSceneNode {
		if n.Absolute != nil {
			r := *n.Absolute
			n.Absolute = &r
		}
		paths[n.Key] = slices.Clone(path)
		children := make([]*expSceneNode, len(n.Children))
		for i, ch := range n.Children {
			children[i] = recurse(ch, append(slices.Clone(path), i))
		}
		n.Children = nil
		return &expSceneNode{n, makeExpVec(children)}
	}
	return &expSnapshot{recurse(s.Root, nil), s.Revision, s.Width, s.Height, s.Focus, s.FocusToken}, paths
}
func (s *expSnapshot) thaw() scene.Scene {
	var recurse func(*expSceneNode) scene.SnapshotNode
	recurse = func(n *expSceneNode) scene.SnapshotNode {
		d := n.data
		if d.Absolute != nil {
			r := *d.Absolute
			d.Absolute = &r
		}
		if n.children.size > 0 {
			d.Children = make([]scene.SnapshotNode, n.children.size)
			for i := range d.Children {
				d.Children[i] = recurse(n.children.get(i))
			}
		}
		return d
	}
	return scene.Scene{Revision: s.rev, Width: s.width, Height: s.height, Focus: s.focus, FocusToken: s.focusToken, Root: recurse(s.root)}
}
func (s *expSnapshot) edit(path []int, edit func(*scene.SnapshotNode)) *expSnapshot {
	var recurse func(*expSceneNode, []int) *expSceneNode
	recurse = func(n *expSceneNode, path []int) *expSceneNode {
		next := *n
		if len(path) == 0 {
			edit(&next.data)
		} else {
			next.children = n.children.set(path[0], recurse(n.children.get(path[0]), path[1:]))
		}
		return &next
	}
	next := *s
	next.rev++
	next.root = recurse(s.root, path)
	return &next
}

type expDelta struct {
	before, after scene.SnapshotNode
	phases        expPhase
}
type diffMetrics struct{ sceneVisits, vectorVisits, changes int }

func diffSnapshots(a, b *expSnapshot, emit func(expDelta)) diffMetrics {
	if a == nil || b == nil || a.width != b.width || a.height != b.height || a.focus != b.focus || a.focusToken != b.focusToken {
		panic("structural recovery required")
	}
	var m diffMetrics
	var walk func(*expSceneNode, *expSceneNode)
	walk = func(x, y *expSceneNode) {
		m.sceneVisits++
		if x == y {
			return
		}
		xn, yn := x.data, y.data
		// Only text and style properties are part of the narrow experiment.
		if xn.Key != yn.Key || xn.Kind != yn.Kind || xn.Binding != yn.Binding || xn.Absolute != yn.Absolute {
			panic("identity changed")
		}
		d := phaseDiff(xn.Style, yn.Style)
		if xn.Label != yn.Label || xn.Caret != yn.Caret {
			d |= expGlyph | expPaint
		}
		if d != 0 {
			m.changes++
			emit(expDelta{xn, yn, d})
		}
		diffExpVec(x.children, y.children, walk, &m.vectorVisits)
	}
	walk(a.root, b.root)
	return m
}

type expMailbox struct{ latest atomic.Pointer[expSnapshot] }

func (m *expMailbox) publish(next *expSnapshot) error {
	for {
		old := m.latest.Load()
		if old != nil && next.rev <= old.rev {
			return fmt.Errorf("stale revision")
		}
		if m.latest.CompareAndSwap(old, next) {
			return nil
		}
	}
}
