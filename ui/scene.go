package ui

import (
	"fmt"
)

type KeyRef struct {
	ID    int
	Epoch uint64
}
type Binding struct {
	Key    string
	Action string
	Target KeyRef
	Row    bool
}
type SceneNode struct {
	Key, Kind, Class, Label string
	Style                   Style
	Caret                   int
	Binding                 Binding
	Children                []SceneNode
}
type Scene struct {
	Revision      uint64
	Width, Height int
	Focus         KeyRef
	FocusToken    uint64
	Root          SceneNode
}

func ExportTree(root *Node, tags map[*Node]Binding) SceneNode {
	var visit func(*Node, string) SceneNode
	visit = func(n *Node, path string) SceneNode {
		bind := tags[n]
		if bind.Key != "" {
			path = bind.Key
		}
		v := SceneNode{Key: path, Kind: n.kind, Class: n.Class, Label: n.Label, Style: n.Style, Caret: n.Caret, Binding: bind}
		for i, c := range n.Children {
			v.Children = append(v.Children, visit(c, fmt.Sprintf("%s/%d", path, i)))
		}
		return v
	}
	return visit(root, "root")
}

type SceneTree struct {
	Root     *Node
	Nodes    map[string]*Node
	Bindings map[string]Binding
	Rows     []string
}

func MountScene(data SceneNode, prior *SceneTree) (*SceneTree, error) {
	tree := &SceneTree{Nodes: map[string]*Node{}, Bindings: map[string]Binding{}}
	var visit func(SceneNode) (*Node, error)
	visit = func(v SceneNode) (*Node, error) {
		if v.Key == "" || tree.Nodes[v.Key] != nil {
			return nil, fmt.Errorf("duplicate or empty scene key: %q", v.Key)
		}
		if v.Kind != "box" && v.Kind != "text" && v.Kind != "button" && v.Kind != "input" && v.Kind != "icon" {
			return nil, fmt.Errorf("unknown node kind %q", v.Kind)
		}
		var n *Node
		if prior != nil {
			n = prior.Nodes[v.Key]
			if n != nil && n.kind != v.Kind {
				n = nil
			}
		}
		if n == nil {
			n = &Node{}
		}
		n.kind = v.Kind
		n.Class = v.Class
		n.Label = v.Label
		n.Style = v.Style
		n.Caret = v.Caret
		n.action = nil
		n.measuredWidth = 0
		n.Children = n.Children[:0]
		tree.Nodes[v.Key] = n
		tree.Bindings[v.Key] = v.Binding
		if v.Binding.Row {
			tree.Rows = append(tree.Rows, v.Key)
		}
		for _, c := range v.Children {
			child, e := visit(c)
			if e != nil {
				return nil, e
			}
			n.Children = append(n.Children, child)
		}
		return n, nil
	}
	root, e := visit(data)
	tree.Root = root
	return tree, e
}
