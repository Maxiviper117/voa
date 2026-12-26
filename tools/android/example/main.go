package main

import (
	_ "embed"
	"fmt"

	"github.com/Maxiviper117/voa/android"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/style"
	"github.com/Maxiviper117/voa/ui"
)

//go:embed fonts/voa-fixture.ttf
var fixtureFont []byte

type model struct {
	Count         int
	Note, Generic string
	Unvaried      bool
}
type message struct {
	Kind int
	Text string
}

const (
	increment   = 1
	editNote    = 2
	clearAxes   = 3
	editGeneric = 4
)

func program() app.Program[model, message] {
	return app.Program[model, message]{
		Window:  app.Window{Title: "Independent Counter", Width: 360, Height: 640, Renderer: ui.CPU},
		Initial: model{Note: "ação", Generic: "ação"},
		Clone:   func(m model) model { return m },
		Feature: app.Reduce[model, message, app.None](func(m model, msg message) app.Step[model, message, app.None] {
			switch msg.Kind {
			case increment:
				m.Count++
			case editNote:
				m.Note = msg.Text
			case editGeneric:
				m.Generic = msg.Text
			case clearAxes:
				m.Unvaried = true
			}
			return app.Next[model, message, app.None](m)
		}),
		RecoverFont: func(rejection style.FontAxisRejection) (message, bool) {
			return message{Kind: clearAxes}, rejection.Family == "app:fixture" && rejection.Variations == "wght=550"
		},
		Controls: func(c *app.Controls[model, message]) *ui.FocusScope {
			count := app.BindControl(c, func(m model) string { return fmt.Sprintf("Count: %d", m.Count) }, func(string) message { return message{} })
			brand := ui.Text("M ação", "text-lg text-slate-900")
			brand.Style.FontFamily = "app:fixture"
			button := ui.ActionButton(c.Scope, "Increment", func() { c.Send(message{Kind: increment}) }, ui.ControlOptions{})
			note := app.BindControl(c, func(m model) string { return m.Note }, func(s string) message { return message{Kind: editNote, Text: s} })
			font := app.BindControl(c, func(m model) style.FontSelection {
				f := style.FontSelection{Family: "app:fixture"}
				if !m.Unvaried {
					f.Variations = "wght=550"
				}
				return f
			}, func(style.FontSelection) message { return message{} })
			notice := app.BindControl(c, func(m model) string {
				if m.Unvaried {
					return "Requested axes rejected; switched to unvaried font."
				}
				return "Explicit variable font axes requested."
			}, func(string) message { return message{} })
			varied := ui.TextInput(c.Scope, "Varied editor", note, ui.ControlOptions{Font: font, AllowIMESurrounding: true})
			genericValue := app.BindControl(c, func(m model) string { return m.Generic }, func(s string) message { return message{Kind: editGeneric, Text: s} })
			generic := ui.TextInput(c.Scope, "System font editor", genericValue, ui.ControlOptions{AllowIMESurrounding: true})
			return ui.NewFocusScope(ui.Box("bg-white p-6 gap-4",
				ui.Text("Independent Counter", "text-xl font-bold text-slate-900"),
				brand, c.Scope.LiveText(count, "text-lg text-slate-900"), button.Root,
				ui.Text("System font", "text-sm text-slate-900"), generic.Root,
				ui.Text("Bundled font", "text-sm text-slate-900"), varied.Root,
				c.Scope.LiveText(notice, "text-xs text-slate-900")), button, generic, varied)
		},
	}
}

func init() {
	if err := android.RegisterFontFamily("app:fixture", android.FontFace{Data: fixtureFont}); err != nil {
		panic(err)
	}
	if err := android.Register(program); err != nil {
		panic(err)
	}
}

func main() {}
