package behavior

import (
	"fmt"
	"strings"
)

// TreeNode describes a keyed item and its parent in a flat tree.
type TreeNode struct {
	ID, Parent, Label string
	Disabled          bool
}

// TreeDataNode represents nested input before parent links are assigned.
type TreeDataNode struct {
	ID, Label string
	Disabled  bool
	Children  []TreeDataNode
}

// VisibleTreeRow describes a displayed node's depth and position in the expanded tree.
type VisibleTreeRow struct {
	Node                  TreeNode
	Level, Index          int
	HasChildren, Expanded bool
}

// TreeCollection indexes nodes and their parent and child relationships.
type TreeCollection struct {
	nodes    []TreeNode
	byID     map[string]TreeNode
	children map[string][]string
}

// NewTreeCollection validates identifiers and parent links and builds a tree index.
func NewTreeCollection(nodes []TreeNode) (*TreeCollection, error) {
	t := &TreeCollection{nodes: append([]TreeNode(nil), nodes...), byID: map[string]TreeNode{}, children: map[string][]string{}}
	for _, n := range nodes {
		if n.ID == "" {
			return nil, fmt.Errorf("empty tree ID")
		}
		if _, ok := t.byID[n.ID]; ok {
			return nil, fmt.Errorf("duplicate tree ID %q", n.ID)
		}
		t.byID[n.ID] = n
	}
	for _, n := range nodes {
		if n.Parent != "" {
			if _, ok := t.byID[n.Parent]; !ok {
				return nil, fmt.Errorf("missing parent %q", n.Parent)
			}
		}
		t.children[n.Parent] = append(t.children[n.Parent], n.ID)
	}
	state := map[string]uint8{}
	var visit func(string) error
	visit = func(id string) error {
		if id == "" || state[id] == 2 {
			return nil
		}
		if state[id] == 1 {
			return fmt.Errorf("tree cycle at %q", id)
		}
		state[id] = 1
		if err := visit(t.byID[id].Parent); err != nil {
			return err
		}
		state[id] = 2
		return nil
	}
	for _, n := range nodes {
		if err := visit(n.ID); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// TreeDataNodes flattens nested input into nodes with explicit parent IDs.
func TreeDataNodes(data []TreeDataNode) ([]TreeNode, error) {
	var out []TreeNode
	var walk func([]TreeDataNode, string)
	walk = func(nodes []TreeDataNode, parent string) {
		for _, n := range nodes {
			out = append(out, TreeNode{n.ID, parent, n.Label, n.Disabled})
			walk(n.Children, n.ID)
		}
	}
	walk(data, "")
	_, err := NewTreeCollection(out)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TreeFromPaths creates parent nodes on demand, preserving first appearance
// and deduplicating shared ancestors. Absolute paths, '.' and '..' are rejected.
func TreeFromPaths(paths []string) ([]TreeNode, error) {
	var out []TreeNode
	seen := map[string]bool{}
	for _, path := range paths {
		path = strings.ReplaceAll(path, "\\", "/")
		parts := strings.Split(path, "/")
		parent := ""
		for _, p := range parts {
			if p == "" || p == "." || p == ".." {
				return nil, fmt.Errorf("invalid tree path %q", path)
			}
			id := p
			if parent != "" {
				id = parent + "/" + p
			}
			if !seen[id] {
				seen[id] = true
				out = append(out, TreeNode{ID: id, Parent: parent, Label: p})
			}
			parent = id
		}
	}
	return out, nil
}

// Node looks up a node by its stable ID.
func (t *TreeCollection) Node(id string) (TreeNode, bool) { n, ok := t.byID[id]; return n, ok }

// Parent looks up the parent of a node if one exists.
func (t *TreeCollection) Parent(id string) (TreeNode, bool) {
	n, ok := t.byID[id]
	if !ok || n.Parent == "" {
		return TreeNode{}, false
	}
	return t.Node(n.Parent)
}

// Children returns the children of a parent in tree order.
func (t *TreeCollection) Children(id string) []TreeNode {
	var out []TreeNode
	for _, child := range t.children[id] {
		out = append(out, t.byID[child])
	}
	return out
}

// Level returns the nesting level of a known node.
func (t *TreeCollection) Level(id string) (int, bool) {
	n, ok := t.byID[id]
	if !ok {
		return 0, false
	}
	level := 0
	for n.Parent != "" {
		level++
		n = t.byID[n.Parent]
	}
	return level, true
}

// VisibleRows flattens the tree according to the set of expanded IDs.
func (t *TreeCollection) VisibleRows(open map[string]bool) []VisibleTreeRow {
	var out []VisibleTreeRow
	var walk func(string, int)
	walk = func(id string, level int) {
		children := t.children[id]
		expanded := len(children) > 0 && open[id]
		out = append(out, VisibleTreeRow{t.byID[id], level, len(out), len(children) > 0, expanded})
		if expanded {
			for _, child := range children {
				walk(child, level+1)
			}
		}
	}
	for _, id := range t.children[""] {
		walk(id, 0)
	}
	return out
}

// VisibleTreeRows returns visible rows for the supplied tree and expansion state.
func VisibleTreeRows(tree *TreeCollection, open map[string]bool) []VisibleTreeRow {
	if tree == nil {
		return nil
	}
	return tree.VisibleRows(open)
}

// TreeCheckState distinguishes unchecked, checked and partially checked subtrees.
type TreeCheckState uint8

// Tree check states distinguish full, partial and empty selections.
const (
	TreeUnchecked TreeCheckState = iota
	TreeChecked
	TreeMixed
)

// TreeCheckedStates derives branch state from selected leaf IDs. Disabled leaves
// participate in aggregation; a user toggle cannot change a disabled subtree.
func TreeCheckedStates(t *TreeCollection, checked map[string]bool) map[string]TreeCheckState {
	states := map[string]TreeCheckState{}
	if t == nil {
		return states
	}
	var visit func(string) TreeCheckState
	visit = func(id string) TreeCheckState {
		children := t.children[id]
		var v TreeCheckState
		if len(children) == 0 {
			if checked[id] {
				v = TreeChecked
			}
		} else {
			first := visit(children[0])
			v = first
			for _, child := range children[1:] {
				if visit(child) != first {
					v = TreeMixed
				}
			}
		}
		states[id] = v
		return v
	}
	for _, root := range t.children[""] {
		visit(root)
	}
	return states
}

// ToggleTreeChecked returns the checked set after a toggle is propagated through the tree.
func ToggleTreeChecked(t *TreeCollection, checked map[string]bool, id string) (map[string]bool, error) {
	if t == nil {
		return nil, fmt.Errorf("missing tree")
	}
	n, ok := t.byID[id]
	if !ok {
		return nil, fmt.Errorf("unknown tree node %q", id)
	}
	next := map[string]bool{}
	for k, v := range checked {
		if v {
			if _, ok := t.byID[k]; ok && len(t.children[k]) == 0 {
				next[k] = true
			}
		}
	}
	// A disabled ancestor disables its whole subtree.
	for cur := n; ; {
		if cur.Disabled {
			return next, nil
		}
		if cur.Parent == "" {
			break
		}
		cur = t.byID[cur.Parent]
	}
	// The aggregate may remain mixed forever due to disabled leaves. Choose
	// the next action using only leaves this action is permitted to change.
	allEnabledChecked := true
	var inspect func(string)
	inspect = func(id string) {
		if t.byID[id].Disabled {
			return
		}
		if len(t.children[id]) == 0 {
			if !next[id] {
				allEnabledChecked = false
			}
			return
		}
		for _, child := range t.children[id] {
			inspect(child)
		}
	}
	inspect(id)
	want := !allEnabledChecked
	var visit func(string)
	visit = func(id string) {
		if t.byID[id].Disabled {
			return
		}
		if len(t.children[id]) == 0 {
			if want {
				next[id] = true
			} else {
				delete(next, id)
			}
			return
		}
		for _, child := range t.children[id] {
			visit(child)
		}
	}
	visit(id)
	return next, nil
}
