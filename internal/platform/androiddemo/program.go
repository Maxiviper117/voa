// Package androiddemo provides the real typed program used by the Android
// interactive acceptance APK and host tests. It is not app runtime code.
package androiddemo

import (
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
)

// Model holds the demo settings in the application actor.
type Model struct {
	Enabled bool
	Volume  int
	Count   int
	Name    string
	Note    string
	Check   ui.CheckboxState
	Choice  string
	Quality string
}

// Message is a typed control intent.
type Message struct {
	Kind    int
	Enabled bool
	Volume  int
	Name    string
	Note    string
	Check   ui.CheckboxState
	Choice  string
	Quality string
}

// Program builds the same real Voa program for native Activity and host tests.
func Program(fault func(error)) app.Program[Model, Message] {
	return app.Program[Model, Message]{
		Window:  app.Window{Title: "Voa native app", Width: 360, Height: 640, Renderer: ui.CPU},
		Initial: Model{Enabled: true, Volume: 40, Name: "Voa", Note: "", Check: ui.CheckboxMixed, Choice: "standard", Quality: "Balanced"},
		Clone:   func(m Model) Model { return m },
		Failure: func(app.Request, app.Failure) Message { return Message{} },
		Fault:   fault,
		Feature: app.Reduce[Model, Message, app.None](func(m Model, msg Message) app.Step[Model, Message, app.None] {
			switch msg.Kind {
			case 1:
				m.Enabled = msg.Enabled
			case 2:
				m.Volume = msg.Volume
			case 3:
				m.Enabled = true
				m.Volume = 40
				m.Count++
				m.Check = ui.CheckboxMixed
				m.Choice = "standard"
				m.Quality = "Balanced"
			case 4:
				m.Name = msg.Name
			case 5:
				m.Note = msg.Note
			case 6:
				m.Check = msg.Check
			case 7:
				m.Choice = msg.Choice
			case 8:
				m.Quality = msg.Quality
			}
			return app.Next[Model, Message, app.None](m)
		}),
		Controls: func(c *app.Controls[Model, Message]) *ui.FocusScope {
			enabled := app.BindControl(c, func(m Model) bool { return m.Enabled }, func(v bool) Message { return Message{Kind: 1, Enabled: v} })
			volume := app.BindControl(c, func(m Model) int { return m.Volume }, func(v int) Message { return Message{Kind: 2, Volume: v} })
			name := app.BindControl(c, func(m Model) string { return m.Name }, func(v string) Message { return Message{Kind: 4, Name: v} })
			editor := ui.TextInput(c.Scope, "Name", name, ui.ControlOptions{AllowIMESurrounding: true})
			note := app.BindControl(c, func(m Model) string { return m.Note }, func(v string) Message { return Message{Kind: 5, Note: v} })
			private := ui.TextInput(c.Scope, "Private note (no IME surrounding text)", note, ui.ControlOptions{})
			toggle := ui.Switch(c.Scope, "Native switch", enabled, ui.ControlOptions{})
			slider := ui.Slider(c.Scope, "Volume", volume, ui.ControlOptions{})
			checkValue := app.BindControl(c, func(m Model) ui.CheckboxState { return m.Check }, func(v ui.CheckboxState) Message { return Message{Kind: 6, Check: v} })
			choice := app.BindControl(c, func(m Model) string { return m.Choice }, func(v string) Message { return Message{Kind: 7, Choice: v} })
			check := ui.TriStateCheckbox(c.Scope, "Select all", checkValue, ui.ControlOptions{})
			standard := ui.Radio(c.Scope, "Standard", choice, "standard", ui.ControlOptions{})
			compact := ui.Radio(c.Scope, "Compact", choice, "compact", ui.ControlOptions{})
			reset := ui.ActionButton(c.Scope, "Reset settings", func() { c.Send(Message{Kind: 3}) }, ui.ControlOptions{})
			var focus *ui.FocusScope
			quality := app.BindControl(c, func(m Model) string { return m.Quality }, func(v string) Message { return Message{Kind: 8, Quality: v} })
			selection := ui.Select(c.Scope, "Quality", quality, []string{"Balanced", "High", "Low"}, func() *ui.FocusScope { return focus }, ui.ControlOptions{})
			focus = ui.NewFocusScope(ui.Box("bg-zinc-100 p-4 gap-4",
				ui.Box("flex-row items-center gap-2", ui.Icon("lucide/zap", "size-6 text-indigo-600"), ui.Text("Voa / Android", "text-xl font-bold text-slate-900")),
				ui.Text("SDL-free native app.Program", "text-sm text-slate-700"),
				ui.Box("bg-white rounded-xl border p-4 gap-4",
					ui.Text("Touch controls", "text-lg font-bold text-slate-900"), toggle.Root, slider.Root, reset.Root, editor.Root, ui.Text("Private note", "text-sm text-slate-700"), private.Root, check.Root, ui.Box("flex-row items-center gap-4", standard.Root, compact.Root), ui.Box("gap-1", ui.Text("Quality", "text-sm text-slate-700"), selection.Root)),
				ui.Text("The Go actor owns the model. No WebView.", "text-sm text-slate-700"),
			), toggle, slider, reset, editor, private, check, standard, compact, selection.Control)
			return focus
		},
	}
}
