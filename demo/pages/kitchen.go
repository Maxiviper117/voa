package pages

import (
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Kitchen holds the mounted navigation and shared controls for native fixtures.
type Kitchen struct {
	Menu     []*ui.Control
	Collapse *ui.Control
	Current  *ui.Signal[string]
	Compact  *ui.Signal[bool]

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
	Page      string
	Collapsed bool
	Lab       LabModel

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
	navigate
	collapse
	labIntent
)

// PreferenceChange describes a validated edit or form action.
type PreferenceChange struct {
	lab    LabMessage
	field  preference
	flag   bool
	text   string
	number int
}

func defaults() Preferences {
	return Preferences{Page: "Gallery", Lab: initialLab(), Alerts: true, Custom: true, AutoSave: true, Name: "Alex", Email: "alex@example.com", Mode: "System", Theme: "System", Volume: 65, Status: "Ready • interact with any component"}
}
func changeSetting(m Preferences, e PreferenceChange) app.Step[Preferences, PreferenceChange, app.None] {
	switch e.field {
	case navigate:
		m.Page = e.text
	case collapse:
		m.Collapsed = e.flag
	case labIntent:
		m.Lab = updateLab(m.Lab, e.lab).Model()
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
		next := defaults()
		next.Page, next.Collapsed, next.Lab = m.Page, m.Collapsed, m.Lab
		m = next
		m.Status = "Preferences reset"
	case save:
		m.Status = "Saved preferences for " + m.Name
	case confirm:
		m.Status = "Confirmed dialog action"
	}
	return app.Next[Preferences, PreferenceChange, app.None](m)
}

// NewKitchen defines the component gallery program. A fixture can observe its mounted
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

	k.Current = text(navigate, func(m Preferences) string { return m.Page })
	k.Compact = flag(collapse, func(m Preferences) bool { return m.Collapsed })
	lab, err := labPanels(c, func(m Preferences) LabModel { return m.Lab }, func(e LabMessage) PreferenceChange { return PreferenceChange{field: labIntent, lab: e} })
	if err != nil {
		panic(err)
	}
	k.mountCatalog(lab)
	return k
}
