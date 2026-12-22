package pages

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/demo/templates"
	"github.com/Maxiviper117/voa/ui"
)

// BehaviorLab composes four independently testable panels.
type BehaviorLab struct {
	Focus              *ui.FocusScope
	Projects, Commands organisms.Picker
	Virtual            organisms.VirtualList
	Actions            organisms.Actions
}

// NewBehaviorLab binds all controls and the agent to the caller's scope.
func NewBehaviorLab(s *ui.Scope) (*BehaviorLab, error) {
	projects, err := organisms.NewPicker(s, organisms.PickerOptions{
		Title: "Project picker", Description: "Type to filter, arrows to highlight, Enter to commit.",
		Placeholder: "Search projects", Empty: "No selection", Prefix: "Selected: ",
		Items: []behavior.ListOption{
			{ID: "alpha", Label: "Alpha project"},
			{ID: "atlas", Label: "Atlas renderer"},
			{ID: "canvas", Label: "Canvas editor"},
			{ID: "motion", Label: "Motion engine"},
			{ID: "archive", Label: "Archived project", Disabled: true},
		},
	})
	if err != nil {
		return nil, err
	}
	commands, err := organisms.NewPicker(s, organisms.PickerOptions{
		Title: "Command palette", Description: "Different UI; same list and selection engine.",
		Placeholder: "Find command", Empty: "No command selected", Prefix: "Command: ",
		Items: []behavior.ListOption{
			{ID: "new", Label: "New workspace"},
			{ID: "open", Label: "Open project"},
			{ID: "settings", Label: "Settings"},
			{ID: "theme", Label: "Change theme"},
			{ID: "help", Label: "Help & shortcuts"},
		},
	})
	if err != nil {
		return nil, err
	}
	virtual, err := organisms.NewVirtualList(s)
	if err != nil {
		return nil, err
	}
	actions, err := organisms.NewActions(s)
	if err != nil {
		return nil, err
	}
	header := ui.Box("flex-row items-center justify-between",
		molecules.Heading("Voa behavior lab", "Reusable Go controllers, real native event handling"),
		ui.Box("bg-white border border-zinc-200 rounded-full px-3 py-2",
			ui.Text("HEADLESS CORE / SDL RENDERING", "text-xs font-mono text-zinc-600")))
	focus := templates.Gallery("bg-zinc-50 p-6 gap-4", []*ui.Node{header}, [][]organisms.Panel{
		{projects.Panel, commands.Panel}, {virtual.Panel, actions.Panel},
	})
	if _, err := ui.RegisterAgentActivation(s, actions.Agent, focus, "notifications", actions.Checkbox, false); err != nil {
		return nil, err
	}
	return &BehaviorLab{Focus: focus, Projects: projects, Commands: commands, Virtual: virtual, Actions: actions}, nil
}
