// Package sidebar builds the keyboard-navigable kitchen menu.
package sidebar

import (
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Menu retains the same controls in both widths so focus survives collapse.
type Menu struct {
	Root   *ui.Node
	Toggle *ui.Control
	Links  []*ui.Control
}

// New uses a single roving tab group for the catalog.
func New(s *ui.Scope, pages []layout.Page, current *ui.Signal[string], compact *ui.Signal[bool]) Menu {
	m := Menu{Root: ui.Box("bg-white border border-zinc-200 p-3 gap-0.5")}
	links := ui.Box("gap-0.5")
	viewport := ui.ScrollView("flex-1", links)
	m.Toggle = ui.ActionButton(s, "Toggle sidebar", func() { compact.Set(!compact.Peek()) }, molecules.Outline())
	opts := ui.ControlOptions{Styles: ui.Styles{Unstyled: true, Instance: ui.Classes{"root": "h-[25px] px-0 rounded-md flex-row items-center hover:bg-zinc-100 checked:bg-indigo-600 focus-visible:ring-2 focus-visible:ring-indigo-300"}}}
	for _, p := range pages {
		link := ui.ChoiceButton(s, p.Title, p.Title, current, opts)
		link.Root.Label = ""
		m.Links = append(m.Links, link)
	}
	s.Effect(func(r ui.Read) {
		small, selected := compact.Get(r), current.Get(r)
		m.Root.Style.W = 222
		m.Toggle.Root.Label = "Collapse sidebar"
		logo := ui.Box("size-9 items-center justify-center rounded-lg bg-indigo-600", ui.Icon("lucide/zap", "size-5 text-white"))
		brand := molecules.Row("gap-3 h-12", logo, ui.Text("Voa", "text-2xl font-semibold text-zinc-950"))
		if small {
			m.Root.Style.W = 70
			brand = ui.Box("h-12 items-center justify-center", logo)
			m.Toggle.Root.Label = "»"
		}
		var nodes []*ui.Node
		group := ""
		for i, p := range pages {
			if group != p.Group {
				group = p.Group
				caption := ui.Box("h-6 justify-center px-2", ui.Text(group, "text-xs font-semibold text-zinc-500"))
				if small {
					caption = ui.Box("h-6 justify-center", ui.Box("h-[1px] bg-zinc-200"))
				}
				nodes = append(nodes, caption)
			}
			fg, accent := "text-zinc-700", "text-zinc-500"
			if selected == p.Title {
				fg, accent = "text-white", "text-white"
			}
			link := m.Links[i].Root
			link.Children = []*ui.Node{ui.Box("w-11 items-center", ui.Text(p.Code, "text-xs font-mono "+accent))}
			if !small {
				link.Children = append(link.Children, ui.Text(p.Title, "text-sm "+fg))
			}
			nodes = append(nodes, link)
		}
		links.Children = nodes
		m.Root.Children = []*ui.Node{brand, m.Toggle.Root, viewport}
	})
	return m
}
