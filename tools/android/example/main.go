package main

import (
	_ "embed"
	"fmt"

	"github.com/Maxiviper117/voa/android"
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
)

//go:embed fonts/voa-fixture.ttf
var fixtureFont []byte

type model struct{ Count int }
type message int

const increment message = 1

func program() app.Program[model, message] {
	return app.Program[model, message]{
		Window:  app.Window{Title: "Independent Counter", Width: 360, Height: 640, Renderer: ui.CPU},
		Initial: model{Count: 0},
		Clone:   func(m model) model { return m },
		Feature: app.Reduce[model, message, app.None](func(m model, msg message) app.Step[model, message, app.None] {
			if msg == increment {
				m.Count++
			}
			return app.Next[model, message, app.None](m)
		}),
		Controls: func(c *app.Controls[model, message]) *ui.FocusScope {
			count := app.BindControl(c, func(m model) string { return fmt.Sprintf("Count: %d", m.Count) }, func(string) message { return 0 })
			brand := ui.Text("M ação", "text-lg text-slate-900")
			brand.Style.FontFamily = "app:fixture"
			button := ui.ActionButton(c.Scope, "Increment", func() { c.Send(increment) }, ui.ControlOptions{})
			return ui.NewFocusScope(ui.Box("bg-white p-6 gap-4",
				ui.Text("Independent Counter", "text-xl font-bold text-slate-900"),
				brand, c.Scope.LiveText(count, "text-lg text-slate-900"), button.Root), button)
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
