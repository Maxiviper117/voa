package organisms

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Preferences contains the values shared by the form and its reset action.
type Preferences struct {
	EmailAlerts, Marketing, Custom, AutoSave *ui.Signal[bool]
	Name, Email, Mode                        *ui.Signal[string]
	Volume                                   *ui.Signal[int]
}

// NewPreferences creates independent settings for one gallery.
func NewPreferences(s *ui.Scope) *Preferences {
	return &Preferences{
		EmailAlerts: s.State(true), Marketing: s.State(false), Custom: s.State(true), AutoSave: s.State(true),
		Name: s.State("Alex"), Email: s.State("alex@example.com"), Mode: s.State("System"), Volume: s.State(65),
	}
}

// Reset updates every bound panel in one batch.
func (v *Preferences) Reset(rt *ui.Runtime) {
	rt.Batch(func() {
		v.EmailAlerts.Set(true)
		v.Marketing.Set(false)
		v.Custom.Set(true)
		v.AutoSave.Set(true)
		v.Name.Set("Alex")
		v.Email.Set("alex@example.com")
		v.Mode.Set("System")
		v.Volume.Set(65)
	})
}

// Form exposes the controls used by the native interaction fixture.
type Form struct {
	Panel
	Save, Name *ui.Control
}

// NewForm binds the text inputs and delegates page actions to the caller.
func NewForm(s *ui.Scope, v *Preferences, save, reset func()) Form {
	var p Form
	p.Save = ui.ActionButton(s, "Save changes", save, ui.ControlOptions{})
	secondary := ui.ActionButton(s, "Reset", reset, molecules.Outline())
	disabled := ui.ActionButton(s, "Disabled action", nil, ui.ControlOptions{Disabled: s.State(true)})
	p.Name = ui.TextInput(s, "Name", v.Name, ui.ControlOptions{})
	email := ui.TextInput(s, "Email", v.Email, ui.ControlOptions{})
	p.Root = molecules.Card("gap-2.5", "Buttons & inputs", "Forms with signal-controlled values.",
		atoms.Caption("BUTTONS"), molecules.Row("gap-3", p.add(p.Save), p.add(secondary)), p.add(disabled),
		atoms.Caption("NAME"), p.add(p.Name), atoms.Caption("EMAIL"), p.add(email))
	return p
}

// Toggles groups checkbox variants and a switch.
type Toggles struct {
	Panel
	Alerts, Marketing, Mixed, Disabled, AutoSave *ui.Control
	All, Indeterminate                           *ui.Signal[bool]
}

// NewToggles builds the checkbox and switch examples.
func NewToggles(s *ui.Scope, v *Preferences) Toggles {
	var p Toggles
	p.Alerts = ui.Checkbox(s, "Email notifications", v.EmailAlerts, ui.ControlOptions{})
	p.Marketing = ui.Checkbox(s, "Marketing updates", v.Marketing, ui.ControlOptions{})
	special := ui.Checkbox(s, "Custom round control", v.Custom, ui.ControlOptions{Styles: ui.Styles{Theme: ui.Classes{"control": "size-5 rounded-md"}, Variant: ui.Classes{"control": "checked:bg-blue-600 checked:border-blue-600"}, Instance: ui.Classes{"control": "size-6 rounded-full border-2", "indicator": "size-4"}}})

	p.All, p.Indeterminate = s.State(false), s.State(true)
	p.Mixed = ui.Checkbox(s, "Select all (mixed)", p.All, ui.ControlOptions{Indeterminate: p.Indeterminate})
	p.Disabled = ui.Checkbox(s, "Disabled option", s.State(false), ui.ControlOptions{Disabled: s.State(true)})
	p.AutoSave = ui.Switch(s, "Auto-save preferences", v.AutoSave, ui.ControlOptions{})
	p.Root = molecules.Card("gap-2.5", "Checkboxes & switches", "Same behavior, different appearance.",
		atoms.Caption("CHECKBOX"), p.add(p.Alerts), p.add(p.Marketing), p.add(special), p.add(p.Mixed), p.add(p.Disabled),
		atoms.Caption("SWITCH"), p.add(p.AutoSave))
	return p
}

// Selection combines radios, a popup and a slider.
type Selection struct {
	Panel
	Dark, System, Volume *ui.Control
	Theme                *ui.SelectControl
	Value                *ui.Signal[string]
}

// NewSelection resolves the page focus scope when the popup opens.
func NewSelection(s *ui.Scope, v *Preferences, focus func() *ui.FocusScope) Selection {
	var p Selection
	light := ui.Radio(s, "Light", v.Mode, "Light", ui.ControlOptions{})
	p.Dark = ui.Radio(s, "Dark", v.Mode, "Dark", ui.ControlOptions{})
	p.System = ui.Radio(s, "System", v.Mode, "System", ui.ControlOptions{})
	p.Value = s.State("System")
	p.Theme = ui.Select(s, "Theme", p.Value, []string{"Light", "Dark", "System"}, focus, ui.ControlOptions{})
	p.Volume = ui.Slider(s, "Volume", v.Volume, ui.ControlOptions{})
	mode := s.LiveText(s.Format(v.Mode, func(v string) string { return "Mode: " + v }), "text-sm text-zinc-700")
	p.Root = molecules.Card("gap-2.5", "Selection & slider", "Radio choices and keyboard controls.",
		atoms.Caption("COLOR MODE"), molecules.Row("gap-3", p.add(light), p.add(p.Dark), p.add(p.System)),
		atoms.Caption("SELECT"), p.add(p.Theme.Control), atoms.Caption("VOLUME"), p.add(p.Volume),
		ui.Box("bg-zinc-50 rounded-md p-3 gap-1", atoms.Caption("CURRENT VALUE"), mode))
	return p
}
