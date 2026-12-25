package scene

import "fmt"

// ExportTree copies a live subtree into snapshot data with the supplied interaction bindings.
func ExportTree(root *Node, tags map[*Node]Binding) SnapshotNode {
	var visit func(*Node, string) SnapshotNode
	visit = func(n *Node, path string) SnapshotNode {
		bind := tags[n]
		if bind.Key != "" {
			path = bind.Key
		}
		v := SnapshotNode{Key: path, Kind: n.Kind, Class: n.Class, Label: n.Label, Style: n.Style, Caret: n.Caret, IMEGeneration: n.IMEGeneration, IMERevision: n.IMERevision, IMEAcceptedSerial: n.IMEAcceptedSerial, IMESession: n.IMESession, SelectionStart: n.SelectionStart, SelectionEnd: n.SelectionEnd, Binding: bind, Scrollable: n.Scrollable, ScrollY: n.ScrollY, AllowIMESurrounding: n.AllowIMESurrounding}
		if n.IMEPreedit != nil && (n.IMEPreedit.Text != "" || n.IMEPreedit.MarkOnly || n.IMEPreedit.EmptyComposition) {
			pre := *n.IMEPreedit
			v.IMEPreedit = &pre
		}
		if n.Absolute != nil {
			rect := *n.Absolute
			v.Absolute = &rect
		}
		for i, c := range n.Children {
			v.Children = append(v.Children, visit(c, fmt.Sprintf("%s/%d", path, i)))
		}
		return v
	}
	return visit(root, "root")
}

// Tree indexes mounted nodes and their bindings by scene key.
type Tree struct {
	Root     *Node
	Nodes    map[string]*Node
	Bindings map[string]Binding
	Rows     []string
	DropKeys []string
	IMEKey   string
}

// MountScene validates snapshot data and reuses compatible nodes from the prior tree.
func MountScene(data SnapshotNode, prior *Tree) (*Tree, error) {
	tree := &Tree{Nodes: map[string]*Node{}, Bindings: map[string]Binding{}}
	var visit func(SnapshotNode) (*Node, error)
	visit = func(v SnapshotNode) (*Node, error) {
		if v.Key == "" || tree.Nodes[v.Key] != nil {
			return nil, fmt.Errorf("duplicate or empty scene key: %q", v.Key)
		}
		if v.Kind != "box" && v.Kind != "text" && v.Kind != "button" && v.Kind != "input" && v.Kind != "icon" {
			return nil, fmt.Errorf("unknown node kind %q", v.Kind)
		}
		var n *Node
		if prior != nil {
			n = prior.Nodes[v.Key]
			if n != nil && n.Kind != v.Kind {
				n = nil
			}
		}
		if n == nil {
			n = &Node{}
		}
		n.Kind = v.Kind
		n.Class = v.Class
		n.Label = v.Label
		n.Style = v.Style
		n.Caret = v.Caret
		n.IMEGeneration = v.IMEGeneration
		n.IMERevision = v.IMERevision
		n.IMEAcceptedSerial = v.IMEAcceptedSerial
		n.IMESession = v.IMESession
		if v.IMEGeneration != 0 {
			if tree.IMEKey != "" || n.Kind != "input" || n.Caret < 0 || v.IMESession == 0 {
				return nil, fmt.Errorf("invalid IME editor")
			}
			tree.IMEKey = v.Key
		}
		n.SelectionStart, n.SelectionEnd = v.SelectionStart, v.SelectionEnd
		n.AllowIMESurrounding = v.AllowIMESurrounding
		if v.IMEPreedit == nil {
			n.IMEPreedit = nil
		} else {
			if v.IMEGeneration == 0 || v.Kind != "input" || !v.IMEPreedit.ValidForLabel(v.Label) || (v.IMEPreedit.Anchored && (!v.AllowIMESurrounding || v.IMERevision == 0)) {
				return nil, fmt.Errorf("invalid IME preedit")
			}
			if n.IMEPreedit == nil || *n.IMEPreedit != *v.IMEPreedit {
				pre := *v.IMEPreedit
				n.IMEPreedit = &pre
			}
		}
		n.Action = nil
		n.Absolute = nil
		n.Scrollable, n.ScrollY, n.Clip = v.Scrollable, v.ScrollY, nil
		if v.Absolute != nil {
			rect := *v.Absolute
			n.Absolute = &rect
		}
		n.MeasuredWidth = 0
		n.MeasuredHeight = 0
		n.Children = n.Children[:0]
		tree.Nodes[v.Key] = n
		tree.Bindings[v.Key] = v.Binding
		if v.Binding.DropID != 0 {
			tree.DropKeys = append(tree.DropKeys, v.Key)
		}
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
