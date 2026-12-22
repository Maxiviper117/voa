package ui

import (
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
)

// SearchPicker is a reusable inline command/list picker. It uses one shared
// headless listbox for ranking and highlighting and a selection controller for
// commit. It is deliberately independent of visual styling and popup placement.
type SearchPicker struct {
	Root      *Node
	Input     *Control
	Controls  []*Control
	Query     *Signal[string]
	Selected  *Signal[string]
	list      *behavior.Listbox
	selection *behavior.Selection
	rows      *Node
	options   map[string]*Control
}

// NewSearchPicker binds a filterable list to a selection signal and an optional choice callback.
func NewSearchPicker(s *Scope, label string, items []behavior.ListOption, selected *Signal[string], onChoose func(string)) (*SearchPicker, error) {
	list, e := behavior.NewListbox(items)
	if e != nil {
		return nil, e
	}
	p := &SearchPicker{Query: s.State(""), Selected: selected, list: list, rows: Box("gap-1"), options: map[string]*Control{}}
	fi := make([]behavior.FocusItem, 0, len(items))
	for _, item := range items {
		fi = append(fi, behavior.FocusItem{Key: item.ID, Label: item.Label, Disabled: item.Disabled, Hidden: item.Hidden})
	}
	p.selection = behavior.NewSelection(fi, false)
	p.Input = TextInput(s, label, p.Query, ControlOptions{})
	p.Controls = append(p.Controls, p.Input)
	choose := func(id string) {
		if !p.list.Highlight(id) {
			return
		}
		option, ok := p.list.Choose()
		if !ok {
			return
		}
		p.selection.Set(option.ID)
		selected.Set(option.ID)
		if onChoose != nil {
			onChoose(option.ID)
		}
		p.refresh()
	}
	for _, item := range items {
		id := item.ID
		c := ActionButton(s, item.Label, func() { choose(id) }, ControlOptions{Disabled: s.State(item.Disabled), Styles: Styles{Instance: Classes{"root": "h-9 bg-white text-zinc-950 border-zinc-200 checked:border-zinc-500 highlighted:bg-zinc-100 highlighted:border-blue-500 hover:bg-zinc-100 disabled:text-zinc-400"}}})
		c.semantics.Role = "option"
		c.semantics.Value = id
		p.options[id] = c
		p.Controls = append(p.Controls, c)
	}
	oldKey := p.Input.key
	p.Input.key = func(e ControlInput) bool {
		switch e.Key {
		case 1073741905:
			p.list.Move(1, true)
		case 1073741906:
			p.list.Move(-1, true)
		case 13:
			if item, ok := p.list.Choose(); ok && !e.Repeat {
				choose(item.ID)
			}
			return true
		default:
			return oldKey(e)
		}
		p.refresh()
		return true
	}
	p.Root = Box("gap-2", Text(label, "text-xs font-semibold text-zinc-600"), p.Input.Root, p.rows)
	// Input's signal is the only source for filter; app may set selection externally.
	s.Effect(func(r Read) {
		p.list.SetQuery(p.Query.Get(r))
		v := selected.Get(r)
		if v != "" {
			p.selection.Set(v)
		} else {
			p.selection.Clear()
		}
		p.refresh()
	})
	return p, nil
}
func (p *SearchPicker) refresh() {
	p.rows.Children = nil
	visible := p.list.Visible()
	for _, option := range visible {
		c := p.options[option.ID]
		c.state.Checked = p.selection.Contains(option.ID)
		c.state.Highlighted = option.ID == p.list.Highlighted()
		c.refresh()
		p.rows.Children = append(p.rows.Children, c.Root)
	}
	if len(visible) == 0 {
		p.rows.Children = []*Node{Text("No matching results", "h-9 text-sm text-zinc-500")}
	}
}

// Highlighted returns the ID of the highlighted result.
func (p *SearchPicker) Highlighted() string { return p.list.Highlighted() }

// ResultCount returns the number of options matching the current filter.
func (p *SearchPicker) ResultCount() int { return len(p.list.Visible()) }

// Summary formats the result count and highlighted ID for display.
func (p *SearchPicker) Summary() string {
	return fmt.Sprintf("%d matches · %s", p.ResultCount(), p.Highlighted())
}
