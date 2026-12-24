package pages

import (
	"fmt"

	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/kitchen/controls"
	"github.com/Maxiviper117/voa/demo/kitchen/foundations"
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/kitchen/reference"
	"github.com/Maxiviper117/voa/demo/kitchen/sidebar"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/demo/templates"
	"github.com/Maxiviper117/voa/ui"
)

func (k *Kitchen) catalog(lab *BehaviorLab) []layout.Page {
	gallery := templates.Gallery("gap-4", nil, [][]organisms.Panel{
		{k.Form.Panel, k.Toggles.Panel, k.Selection.Panel},
		{k.Tabs.Panel, k.Shortcuts.Panel, k.Dialog.Panel},
	})
	pages := []layout.Page{{Group: "EXPLORE", Title: "Gallery", Code: "00", Description: "Edit shared preferences here or explore an individual component in the sidebar.", Panel: organisms.Panel{Root: gallery.Root, Controls: gallery.Controls}}}
	pages = append(pages, reference.Index(k.Scope, k.Current))
	pages = append(pages, foundations.Pages(k.Scope, k.Settings)...)
	pages = append(pages, controls.Inputs(k.Scope, k.Settings, k.Form, k.Toggles, k.Selection)...)
	const group = "NAVIGATION"
	pages = append(pages,
		layout.Example(group, "Tabs", "Tb", "Switch views with a single tab stop.", "ui.ChoiceButton", "Select Details or use the arrows.\nHome and End jump to the edges.", k.Tabs.Panel),
		layout.Example(group, "Disclosure", "Di", "Show or hide supporting content from the keyboard.", "ui.Disclosure", "Press Enter or Space to toggle\nthe shortcut reference.", k.Shortcuts.Panel),
		layout.Example(group, "Dialogs", "Dl", "Keep keyboard focus inside a modal until dismissal.", "ui.Dialog", "Tab cycles between the actions.\nEscape returns to the trigger.\nConfirm updates the status bar.", k.Dialog.Panel),
		layout.Example(group, "Keyboard focus", "Kb", "Follow keyboard focus through enabled and disabled controls.", "ui.FocusScope", "Use Tab and Shift + Tab.\nThe disabled control is skipped.\nSpace activates the focused button.", layout.Preview("Focus order", "Name, save and reset", k.Form.Name, k.Form.Save, k.Form.Disabled, k.Form.Reset)))
	return append(pages, controls.Behavior(lab.Projects, lab.Commands, lab.Virtual, lab.Actions)...)
}

func (k *Kitchen) mountCatalog(lab *BehaviorLab) {
	s := k.Scope
	pages := k.catalog(lab)
	menu := sidebar.New(s, pages, k.Current, k.Compact)
	k.Collapse, k.Menu = menu.Toggle, menu.Links
	body := ui.Box("gap-4")
	viewport := ui.ScrollView("flex-1", body)
	footer := ui.Box("h-11 flex-row justify-between items-center border border-zinc-200 rounded-lg bg-white px-4",
		molecules.Row("gap-3", ui.Box("size-2 bg-indigo-600 rounded-full"), s.LiveText(k.Status, "text-sm text-zinc-700")),
		atoms.Caption("TAB    /    SPACE    /    ESC"))
	root := ui.Box("flex-row bg-zinc-50", menu.Root, ui.Box("flex-1 p-5 gap-4", viewport, footer))
	k.Focus = ui.NewFocusScope(root)
	var previous string
	s.Effect(func(r ui.Read) {
		selected := k.Current.Get(r)
		for i, page := range pages {
			if selected != page.Title {
				continue
			}
			if previous != "" && previous != selected && k.Focus.Focused != menu.Links[i] {
				k.Focus.Focus(menu.Links[i], false)
			}
			if previous != selected {
				viewport.ScrollY = 0
			}
			previous = selected
			title := page.Title
			if i == 0 {
				title = "Component kitchen sink"
			}
			header := ui.Box("gap-2",
				ui.Box("flex-row justify-between items-center", ui.Text("VOA    /    "+page.Group, "text-xs font-semibold text-indigo-600"), atoms.Mono(fmt.Sprintf("%02d  /  %02d", i+1, len(pages)))),
				molecules.Heading(title, page.Description))
			body.Children = []*ui.Node{header, page.Root}
			k.Focus.Controls = append([]*ui.Control{menu.Toggle}, menu.Links...)
			k.Focus.Controls = append(k.Focus.Controls, page.Controls...)
			return
		}
	})
	if _, err := ui.RegisterAgentActivation(s, lab.Actions.Agent, k.Focus, "notifications", lab.Actions.Checkbox, false); err != nil {
		panic(err)
	}
}
