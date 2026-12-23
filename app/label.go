package app

import (
	"fmt"
	"github.com/Maxiviper117/voa/ui"
	"maps"
	"slices"
	"unicode/utf8"
)

type labelSelector struct {
	index int
	text  ReadOnly[string]
}

// SelectLabel associates a selector with the stable scene key of a label
// or end-caret editor. Use its preview to construct the initial view.
func SelectLabel[M any](p *Projections[M], key string, pick func(M) string) ReadOnly[string] {
	if p.labels == nil {
		p.labels = map[string]labelSelector{}
	}
	if _, ok := p.labels[key]; ok || key == "" {
		panic("invalid label key")
	}
	v := Select(p, pick)
	p.labels[key] = labelSelector{len(p.selectors) - 1, v}
	return v
}

func sameScopes(a, b Tree) bool { return maps.Equal(a.parents, b.parents) }

func (p *Projections[M]) patch(root ui.SceneNode, m M, key string) (ui.SceneNode, func(), error) {
	l, ok := p.labels[key]
	if !ok {
		return root, nil, fmt.Errorf("unknown label %q", key)
	}
	p.evaluations++
	set := p.selectors[l.index](m)
	n, found := replaceLabel(root, key, l.text.Preview())
	if !found {
		return root, nil, fmt.Errorf("missing node %q", key)
	}
	return n, func() { p.patches++; p.rt.Batch(set) }, nil
}

// Copy only the path to the edited node. Published siblings stay immutable.
func replaceLabel(n ui.SceneNode, key, text string) (ui.SceneNode, bool) {
	if n.Key == key {
		n.Label = text
		if n.Kind == "input" && n.Caret >= 0 {
			n.Caret = utf8.RuneCountInString(text)
		}
		return n, true
	}
	for i, c := range n.Children {
		if child, ok := replaceLabel(c, key, text); ok {
			n.Children = slices.Clone(n.Children)
			n.Children[i] = child
			return n, true
		}
	}
	return n, false
}
