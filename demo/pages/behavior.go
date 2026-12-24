package pages

import (
	"github.com/Maxiviper117/voa/app"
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

// LabModel owns committed choices, list position, order and agent policy.
type LabModel struct {
	Project, Command string
	Allow, Notify    bool
	Order            [4]string
	Offset           float64
}
type labAction uint8

const (
	pickProject labAction = iota + 1
	pickCommand
	notifications
	permission
	scroll
	moveBuild
)

// LabMessage records a validated lab intent.
type LabMessage struct {
	action labAction
	choice string
	flag   bool
	offset float64
}

func updateLab(m LabModel, e LabMessage) app.Step[LabModel, LabMessage, app.None] {
	switch e.action {
	case pickProject:
		m.Project = e.choice
	case pickCommand:
		m.Command = e.choice
	case notifications:
		m.Notify = e.flag
	case permission:
		m.Allow = e.flag
	case scroll:
		m.Offset = e.offset
	case moveBuild:
		r, err := behavior.NewReorder(m.Order[:])
		if err != nil {
			panic(err)
		}
		if r.Grab("Build") {
			r.Step(1)
			r.Drop()
			copy(m.Order[:], r.Rows())
		}
	}
	return app.Next[LabModel, LabMessage, app.None](m)
}

func initialLab() LabModel {
	return LabModel{Allow: true, Order: [4]string{"Design", "Build", "Review", "Ship"}}
}

// NewBehaviorLab defines a typed program for the behavior gallery.
func NewBehaviorLab() app.Program[LabModel, LabMessage] {
	return app.Program[LabModel, LabMessage]{
		Window:  app.Window{Title: "Voa — Behavior lab", Width: 1320, Height: 1040},
		Initial: initialLab(),
		Clone:   func(m LabModel) LabModel { return m },
		Feature: app.Reduce[LabModel, LabMessage, app.None](updateLab),
		Controls: func(c *app.Controls[LabModel, LabMessage]) *ui.FocusScope {
			p, err := mountLab(c)
			if err != nil {
				panic(err)
			}
			return p.Focus
		},
	}
}

// BehaviorStory exposes the mounted controls for native interaction checks.
func BehaviorStory() (*BehaviorLab, *app.Story[LabModel, LabMessage], error) {
	p := NewBehaviorLab()
	var lab *BehaviorLab
	p.Controls = func(c *app.Controls[LabModel, LabMessage]) *ui.FocusScope {
		var err error
		lab, err = mountLab(c)
		if err != nil {
			panic(err)
		}
		return lab.Focus
	}
	story, err := app.NewStory(p)
	return lab, story, err
}
func mountLab(c *app.Controls[LabModel, LabMessage]) (*BehaviorLab, error) {
	lab, err := labPanels(c, func(m LabModel) LabModel { return m }, func(e LabMessage) LabMessage { return e })
	if err != nil {
		return nil, err
	}
	header := ui.Box("flex-row items-center justify-between",
		molecules.Heading("Voa behavior lab", "Reusable Go controllers, real native event handling"),
		ui.Box("bg-white border border-zinc-200 rounded-full px-3 py-2",
			ui.Text("HEADLESS CORE / SDL RENDERING", "text-xs font-mono text-zinc-600")))
	focus := templates.Gallery("bg-zinc-50 p-6 gap-4", []*ui.Node{header}, [][]organisms.Panel{
		{lab.Projects.Panel, lab.Commands.Panel}, {lab.Virtual.Panel, lab.Actions.Panel},
	})
	if _, err := ui.RegisterAgentActivation(c.Scope, lab.Actions.Agent, focus, "notifications", lab.Actions.Checkbox, false); err != nil {
		return nil, err
	}
	lab.Focus = focus
	return lab, nil
}

// labPanels shares the same controllers and typed intents between both galleries.
func labPanels[M, Msg any](c *app.Controls[M, Msg], read func(M) LabModel, wrap func(LabMessage) Msg) (*BehaviorLab, error) {
	s := c.Scope
	project := app.BindControl(c, func(m M) string { return read(m).Project }, func(id string) Msg { return wrap(LabMessage{action: pickProject, choice: id}) })
	command := app.BindControl(c, func(m M) string { return read(m).Command }, func(id string) Msg { return wrap(LabMessage{action: pickCommand, choice: id}) })
	notify := app.BindControl(c, func(m M) bool { return read(m).Notify }, func(v bool) Msg { return wrap(LabMessage{action: notifications, flag: v}) })
	allow := app.BindControl(c, func(m M) bool { return read(m).Allow }, func(v bool) Msg { return wrap(LabMessage{action: permission, flag: v}) })
	offset := app.BindControl(c, func(m M) float64 { return read(m).Offset }, func(v float64) Msg { return wrap(LabMessage{action: scroll, offset: v}) })
	order := app.BindControl(c, func(m M) [4]string { return read(m).Order }, func([4]string) Msg { return wrap(LabMessage{action: moveBuild}) })
	projects, err := organisms.NewPicker(s, project, organisms.PickerOptions{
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
	commands, err := organisms.NewPicker(s, command, organisms.PickerOptions{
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
	virtual, err := organisms.NewVirtualList(s, offset)
	if err != nil {
		return nil, err
	}
	actions, err := organisms.NewActions(s, notify, allow, order, func() { c.Send(wrap(LabMessage{action: moveBuild})) })
	if err != nil {
		return nil, err
	}
	return &BehaviorLab{Projects: projects, Commands: commands, Virtual: virtual, Actions: actions}, nil
}
