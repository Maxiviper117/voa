package pages

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/demo/templates"
	"github.com/Maxiviper117/voa/ui"
)

// Kitchen assembles the preferences gallery and its reactive state.
type Kitchen struct {
	Scope     *ui.Scope
	Focus     *ui.FocusScope
	Settings  *organisms.Preferences
	Status    *ui.Signal[string]
	Form      organisms.Form
	Toggles   organisms.Toggles
	Selection organisms.Selection
	Tabs      organisms.Tabs
	Shortcuts organisms.Shortcuts
	Dialog    organisms.Confirmation
}

// NewKitchen builds the page without opening a window. Dispose Scope when done.
func NewKitchen() *Kitchen {
	rt := ui.NewRuntime()
	s := rt.Scope()
	v := organisms.NewPreferences(s)
	k := &Kitchen{Scope: s, Settings: v, Status: s.State("Ready • interact with any component")}
	focus := func() *ui.FocusScope { return k.Focus }
	k.Form = organisms.NewForm(s, v,
		func() { k.Status.Set("Saved preferences for " + v.Name.Peek()) },
		func() { v.Reset(rt); k.Status.Set("Preferences reset") })
	k.Toggles = organisms.NewToggles(s, v)
	k.Selection = organisms.NewSelection(s, v, focus)
	k.Tabs = organisms.NewTabs(s)
	k.Shortcuts = organisms.NewShortcuts(s)
	k.Dialog = organisms.NewConfirmation(s, focus, func() { k.Status.Set("Confirmed dialog action") })

	brand := ui.Box("flex-row justify-between items-center h-12",
		molecules.Row("gap-3",
			ui.Box("size-10 bg-zinc-950 rounded-lg items-center justify-center",
				ui.Icon("lucide/zap", "size-6 text-white")),
			ui.Box("gap-1",
				ui.Text("Voa", "text-2xl font-semibold text-zinc-950"),
				ui.Text("NATIVE GO UI / PRIMITIVES", "text-xs font-mono text-zinc-500"))),
		ui.Box("bg-white border border-zinc-200 rounded-full px-3 py-2",
			atoms.Caption("REACTIVE  •  UTILITY-FIRST  •  NO WEBVIEW")))
	heading := molecules.Heading("Component kitchen sink", "Live controls, shared behavior, and fully customizable styling slots.")
	status := s.LiveText(k.Status, "text-sm text-zinc-700")
	footer := ui.Box("h-12 flex-row justify-between items-center border border-zinc-200 rounded-lg bg-white px-4",
		molecules.Row("gap-3",
			ui.Box("size-2 bg-blue-600 rounded-full"), status),
		atoms.Caption("CLICK / TAB / SPACE / ESC"))
	k.Focus = templates.Gallery("bg-zinc-50 p-7 gap-4", []*ui.Node{brand, heading}, [][]organisms.Panel{
		{k.Form.Panel, k.Toggles.Panel, k.Selection.Panel},
		{k.Tabs.Panel, k.Shortcuts.Panel, k.Dialog.Panel},
	}, footer)
	return k
}
