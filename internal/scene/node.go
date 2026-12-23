package scene

import (
	"github.com/Maxiviper117/voa/internal/layout"
	"github.com/Maxiviper117/voa/style"
)

type Rect = layout.Rect

type Node struct {
	Label, Class  string
	Style         style.Style
	Children      []*Node
	Bounds        Rect
	Action        func()
	Kind          string
	Bound         bool
	Caret         int
	MeasuredWidth float64
	Absolute      *Rect // renderer-local anchored overlay geometry
}

func MakeNode(kind, label, class string, children ...*Node) *Node {
	st, err := style.ParseClasses(class)
	if err != nil {
		panic(err)
	}
	return &Node{Label: label, Class: class, Style: st, Children: children, Kind: kind, Caret: -1}
}
func Box(class string, children ...*Node) *Node { return MakeNode("box", "", class, children...) }
func Text(label, class string) *Node            { return MakeNode("text", label, class) }
func Button(label, class string, action func()) *Node {
	n := MakeNode("button", label, class)
	n.Action = action
	return n
}
func (n *Node) IsButton() bool { return n.Kind == "button" }

var nodeLayout = layout.Access[*Node]{
	Style:         func(n *Node) style.Style { return n.Style },
	Kind:          func(n *Node) string { return n.Kind },
	Label:         func(n *Node) string { return n.Label },
	MeasuredWidth: func(n *Node) float64 { return n.MeasuredWidth },
	Children:      func(n *Node) []*Node { return n.Children },
	Absolute:      func(n *Node) *Rect { return n.Absolute },
	SetBounds:     func(n *Node, r Rect) { n.Bounds = r },
}

func (n *Node) Preferred() (float64, float64) { return nodeLayout.Preferred(n) }
func (n *Node) Layout(r Rect)                 { nodeLayout.Layout(n, r) }
func (n *Node) Click(x, y float64) bool {
	b := n.Bounds
	if x < b.X || y < b.Y || x >= b.X+b.W || y >= b.Y+b.H {
		return false
	}
	for _, c := range n.Children {
		if c.Click(x, y) {
			return true
		}
	}
	if n.Action != nil {
		n.Action()
		return true
	}
	return false
}
func (n *Node) Find(label string) *Node {
	if n.Label == label {
		return n
	}
	for _, c := range n.Children {
		if v := c.Find(label); v != nil {
			return v
		}
	}
	return nil
}
