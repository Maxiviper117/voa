// Package layout composes the kitchen gallery and its feature workbench.
package layout

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
	"strings"
)

// Page pairs a navigation destination with its mounted example.
type Page struct {
	Group, Title, Code, Description string
	organisms.Panel
}

// Example pairs a live panel with a keyboard or pointer exercise.
func Example(group, title, code, description, api, exercise string, p organisms.Panel) Page {
	guide := ui.Box("w-80 gap-4 bg-zinc-950 rounded-xl p-5",
		ui.Text("IN THIS EXAMPLE", "text-xs font-semibold text-indigo-300"),
		ui.Text(api, "text-lg font-mono text-white"),
		ui.Box("h-[1px] bg-zinc-700"),
		ui.Text("Try it", "text-base font-semibold text-white"))
	for _, line := range strings.Split(exercise, "\n") {
		guide.Children = append(guide.Children, ui.Text(line, "text-sm text-zinc-300"))
	}
	p.Root = ui.Box("flex-row gap-4", p.Root, guide)
	return Page{Group: group, Title: title, Code: code, Description: description, Panel: p}
}

// Preview registers each supplied control once, in visual order.
func Preview(title, desc string, cs ...*ui.Control) organisms.Panel {
	var nodes []*ui.Node
	for _, c := range cs {
		nodes = append(nodes, c.Root)
	}
	return organisms.Panel{Root: molecules.Card("gap-4", title, desc, nodes...), Controls: cs}
}

// Readout projects a live value below an example.
func Readout(p organisms.Panel, label string, value *ui.Node) organisms.Panel {
	p.Root.Children = append(p.Root.Children, ui.Box("bg-zinc-50 rounded-md p-4 gap-2", atoms.Caption(label), value))
	return p
}
