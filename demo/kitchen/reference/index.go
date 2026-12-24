// Package reference presents the complete embedded behavior catalogue.
package reference

import (
	"fmt"
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
	"strings"
)

var examples = map[string]string{
	"createRovingFocus": "Radio groups", "createTypeahead": "Select", "createSelection": "Search picker",
	"bindDrag": "Sliders & drag", "dragThreshold": "Sliders & drag", "createReorder": "Reordering",
	"createListbox": "Command palette", "createVirtualizer": "Virtual list", "position": "Select",
	"dispatch": "Buttons", "sourceOf": "Agent actions", "createAgent": "Agent actions",
}

// Index lets a reader filter by SDK name and step through matching entries.
func Index(s *ui.Scope, current *ui.Signal[string]) layout.Page {
	entries, err := behavior.Catalogue()
	if err != nil {
		panic(err)
	}
	byID := map[string]behavior.CatalogueEntry{}
	var items []behavior.ListOption
	for _, e := range entries {
		byID[e.SDK] = e
		items = append(items, behavior.ListOption{ID: e.SDK, Label: e.SDK})
	}
	list, err := behavior.NewListbox(items)
	if err != nil {
		panic(err)
	}
	query := s.State("")
	revision := s.State(0)
	input := ui.TextInput(s, "Find a behavior", query, ui.ControlOptions{})
	move := func(label string, delta int) *ui.Control {
		return ui.ActionButton(s, label, func() { list.Move(delta, true); revision.Set(revision.Peek() + 1) }, molecules.Outline())
	}
	prev, next := move("Previous feature", -1), move("Next feature", 1)
	clear := ui.ActionButton(s, "Clear search", func() { query.Set("") }, molecules.Outline())
	open := ui.ActionButton(s, "Open example", func() {
		if dest := examples[list.Highlighted()]; dest != "" {
			current.Set(dest)
		}
	}, ui.ControlOptions{})
	result := ui.Box("gap-4")
	s.Effect(func(r ui.Read) {
		filter := query.Get(r)
		if list.Query() != filter {
			list.SetQuery(filter)
			list.Home()
		}
		revision.Get(r)
		id := list.Highlighted()
		e, ok := byID[id]
		if !ok {
			result.Children = []*ui.Node{atoms.Note("No matching behavior. Clear the search to start again.")}
			return
		}
		visible := list.Visible()
		position := 0
		for i, item := range visible {
			if item.ID == id {
				position = i + 1
				break
			}
		}
		result.Children = []*ui.Node{atoms.Mono(fmt.Sprintf("FEATURE  %03d / %03d", position, len(visible))), ui.Text(e.SDK, "text-2xl font-semibold text-zinc-950"), ui.Text(e.Status, "text-sm text-indigo-600"), atoms.Caption("GO IMPLEMENTATION")}
		for _, line := range wrap(e.Equivalent) {
			result.Children = append(result.Children, ui.Text(line, "text-sm font-mono text-zinc-700"))
		}
		result.Children = append(result.Children, atoms.Mono("behavior/"+e.Guide))
		if examples[id] != "" {
			result.Children = append(result.Children, molecules.Row("", open.Root))
		}
	})
	root := molecules.Card("gap-4", "Behavior reference", "Find a behavior by SDK name, or step through all entries.", input.Root, molecules.Row("gap-2", prev.Root, next.Root, clear.Root), result)
	return layout.Example("EXPLORE", "Feature index", "Fx", fmt.Sprintf("Browse all %d SDK mappings and their native support status.", len(entries)), "behavior.Catalogue", "Try createVirtualizer.\nOpen example jumps directly to\nthe live list. Headless entries\nshow their Go APIs and guide.", organisms.Panel{Root: root, Controls: []*ui.Control{input, prev, next, clear, open}})
}

func wrap(text string) []string {
	var lines []string
	for _, word := range strings.Fields(text) {
		if len(lines) == 0 || len(lines[len(lines)-1])+len(word) > 58 {
			lines = append(lines, word)
		} else {
			lines[len(lines)-1] += " " + word
		}
	}
	return lines
}
