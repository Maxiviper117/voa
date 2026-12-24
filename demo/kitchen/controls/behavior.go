package controls

import (
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/organisms"
)

// Behavior composes search, windowing and policy examples from Behavior Lab.
func Behavior(projects, commands organisms.Picker, list organisms.VirtualList, actions organisms.Actions) []layout.Page {
	const group = "BEHAVIOR"
	return []layout.Page{
		layout.Example(group, "Search picker", "Sp", "Filter a collection while keeping selection separate from the search query.", "ui.NewSearchPicker", "Search for atlas and press Enter.\nArchived items cannot be selected.", projects.Panel),
		layout.Example(group, "Command palette", "Cp", "Use the same search controller for workspace commands.", "ui.NewSearchPicker", "Type settings and press Enter.\nThe example reports the command\nwithout changing your machine.", commands.Panel),
		layout.Example(group, "Virtual list", "Vl", "Browse a thousand records with a five-row viewport.", "behavior.Virtualizer", "Jump to row 500.\nPage forward and back.\nWatch the mounted count.", list.Panel),
		layout.Example(group, "Reordering", "Ro", "Move an item without changing its identity.", "behavior.NewReorder", "Move Build past Review.\nMove again to reach the end.\nThe last item stays in bounds.", actions.Reorder),
		layout.Example(group, "Agent actions", "Ag", "Inspect the source and permission check for an activation.", "ui.RegisterAgentActivation", "Toggle Notifications directly.\nTry Agent toggle, then revoke\npermission and try again.", actions.Activation),
	}
}
