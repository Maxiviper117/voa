package pages

import (
	"github.com/Maxiviper117/voa/app"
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

// Preferences is the immutable settings model of the kitchen gallery.
type Preferences struct {
	Alerts, Marketing, Custom, AutoSave bool
	Name, Email, Mode, Theme, Status    string
	Volume                              int
}
type preference uint8

const (
	alerts preference = iota + 1
	marketing
	custom
	autosave
	name
	email
	mode
	theme
	volume
	save
	resetForm
	confirm
)

// PreferenceChange describes a validated edit or form action.
type PreferenceChange struct {
	field  preference
	flag   bool
	text   string
	number int
}

func defaults() Preferences {
	return Preferences{Alerts: true, Custom: true, AutoSave: true, Name: "Alex", Email: "alex@example.com", Mode: "System", Theme: "System", Volume: 65, Status: "Ready • interact with any component"}
}
func changeSetting(m Preferences, e PreferenceChange) app.Step[Preferences, PreferenceChange, app.None] {
	switch e.field {
	case alerts:
		m.Alerts = e.flag
	case marketing:
		m.Marketing = e.flag
	case custom:
		m.Custom = e.flag
	case autosave:
		m.AutoSave = e.flag
	case name:
		m.Name = e.text
	case email:
		m.Email = e.text
	case mode:
		m.Mode = e.text
	case theme:
		m.Theme = e.text
	case volume:
		m.Volume = max(0, min(100, e.number))
	case resetForm:
		m = defaults()
		m.Status = "Preferences reset"
	case save:
		m.Status = "Saved preferences for " + m.Name
	case confirm:
		m.Status = "Confirmed dialog action"
	}
	return app.Next[Preferences, PreferenceChange, app.None](m)
}

// NewKitchen defines the settings program. A fixture can observe its mounted
// controls by passing a handle to KitchenStory.
func NewKitchen() app.Program[Preferences, PreferenceChange] {
	return app.Program[Preferences, PreferenceChange]{
		Window:  app.Window{Title: "Voa — Component kitchen sink", Width: 1320, Height: 924},
		Initial: defaults(), Clone: func(m Preferences) Preferences { return m },
		Feature:  app.Reduce[Preferences, PreferenceChange, app.None](changeSetting),
		Controls: func(c *app.Controls[Preferences, PreferenceChange]) *ui.FocusScope { return mountKitchen(c).Focus },
	}
}

// KitchenStory mounts isolated handles for deterministic native fixture input.
func KitchenStory() (*Kitchen, *app.Story[Preferences, PreferenceChange], error) {
	p := NewKitchen()
	var k *Kitchen
	p.Controls = func(c *app.Controls[Preferences, PreferenceChange]) *ui.FocusScope {
		k = mountKitchen(c)
		return k.Focus
	}
	story, err := app.NewStory(p)
	return k, story, err
}

// EnableMarketing requests an external model edit in the native fixture.
func EnableMarketing() PreferenceChange { return PreferenceChange{field: marketing, flag: true} }

func mountKitchen(c *app.Controls[Preferences, PreferenceChange]) *Kitchen {
	s := c.Scope
	flag := func(field preference, read func(Preferences) bool) *ui.Signal[bool] {
		return app.BindControl(c, read, func(b bool) PreferenceChange { return PreferenceChange{field: field, flag: b} })
	}
	text := func(field preference, read func(Preferences) string) *ui.Signal[string] {
		return app.BindControl(c, read, func(t string) PreferenceChange { return PreferenceChange{field: field, text: t} })
	}
	v := &organisms.Preferences{
		EmailAlerts: flag(alerts, func(m Preferences) bool { return m.Alerts }),
		Marketing:   flag(marketing, func(m Preferences) bool { return m.Marketing }),
		Custom:      flag(custom, func(m Preferences) bool { return m.Custom }),
		AutoSave:    flag(autosave, func(m Preferences) bool { return m.AutoSave }),
		Name:        text(name, func(m Preferences) string { return m.Name }),
		Email:       text(email, func(m Preferences) string { return m.Email }),
		Mode:        text(mode, func(m Preferences) string { return m.Mode }),
		Theme:       text(theme, func(m Preferences) string { return m.Theme }),
		Volume:      app.BindControl(c, func(m Preferences) int { return m.Volume }, func(n int) PreferenceChange { return PreferenceChange{field: volume, number: n} }),
	}
	k := &Kitchen{Scope: s, Settings: v, Status: text(0, func(m Preferences) string { return m.Status })}
	focus := func() *ui.FocusScope { return k.Focus }
	k.Form = organisms.NewForm(s, v, func() { c.Send(PreferenceChange{field: save}) }, func() { c.Send(PreferenceChange{field: resetForm}) })
	k.Toggles = organisms.NewToggles(s, v)
	k.Selection = organisms.NewSelection(s, v, focus)
	k.Tabs = organisms.NewTabs(s)
	k.Shortcuts = organisms.NewShortcuts(s)
	k.Dialog = organisms.NewConfirmation(s, focus, func() { c.Send(PreferenceChange{field: confirm}) })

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
