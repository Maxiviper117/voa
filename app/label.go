package app

import (
	"github.com/Maxiviper117/voa/ui"
	"maps"
	"slices"
	"unicode/utf8"
)

// BindLabel projects text directly onto a keyed node in a Template.
// For visibility, actions and focus use Select, which invalidates structure.
func BindLabel[M any](p *Projections[M], key string, pick func(M) string) {
	if p.labels == nil {
		p.labels = map[string]ReadOnly[string]{}
	}
	if _, ok := p.labels[key]; ok || key == "" {
		panic("invalid label key")
	}
	p.labels[key] = selectValue(p, pick, false)
}

func sameScopes(a, b Tree) bool { return maps.Equal(a.parents, b.parents) }

func (p *Projections[M]) patch(root ui.SceneNode, rebuild bool) (ui.SceneNode, uint64) {
	var count uint64
	for key, l := range p.labels {
		if !rebuild && l.Preview() == l.value.Peek() {
			continue
		}
		if n, found := replaceLabel(root, key, l.Preview()); found {
			root = n
			if !rebuild {
				count++
			}
		}
	}
	return root, count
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
