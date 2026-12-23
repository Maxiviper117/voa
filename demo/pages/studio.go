package pages

import (
	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
	"strconv"
)

// Studio contains both counter values and the current selection.
type Studio struct {
	Count, Alt int
	UseB       bool
}

// CounterAction describes an operation on the selected source.
type CounterAction uint8

const (
	decrement CounterAction = iota
	increment
	reset
	toggle
)

func updateStudio(m Studio, msg CounterAction) app.Step[Studio, CounterAction, app.None] {
	active := &m.Count
	if m.UseB {
		active = &m.Alt
	}
	switch msg {
	case decrement:
		*active--
	case increment:
		*active++
	case reset:
		m = Studio{Alt: 10}
	case toggle:
		m.UseB = !m.UseB
	}
	return app.Next[Studio, CounterAction, app.None](m)
}

// NewStudio projects the selected counter into the playground.
func NewStudio() app.Program[Studio, CounterAction] {
	return app.Program[Studio, CounterAction]{
		Window:  app.Window{Title: "Voa - Reactivity playground", Width: 1160, Height: 700},
		Initial: Studio{Alt: 10}, Clone: func(m Studio) Studio { return m },
		Feature: app.Reduce[Studio, CounterAction, app.None](updateStudio),
		Project: func(p *app.Projections[Studio]) func(*app.View[CounterAction], Studio) *ui.Node {
			active := app.Select(p, func(m Studio) int {
				if m.UseB {
					return m.Alt
				}
				return m.Count
			})
			return func(v *app.View[CounterAction], m Studio) *ui.Node { return studioPage(v, m, active.Preview()) }
		},
	}
}

func studioPage(v *app.View[CounterAction], m Studio, selected int) *ui.Node {
	count, alt, doubled := m.Count, m.Alt, selected*2
	mode, parity := "Counter A", "Even"
	if m.UseB {
		mode = "Counter B"
	}
	if selected%2 != 0 {
		parity = "Odd"
	}
	num := func(n int, classes string) *ui.Node { return ui.Text(strconv.Itoa(n), classes) }
	button := func(label, classes string, msg CounterAction) *ui.Node {
		return v.Action(label, ui.Button(label, classes, nil), msg)
	}
	main := ui.Box("flex-1 bg-slate-950 p-8 gap-5",
		ui.Box("flex-row items-center justify-between h-16",
			ui.Box("gap-1",
				ui.Text("Reactivity playground", "text-3xl font-semibold"),
				atoms.Label("A retained native UI, updated by typed Go signals.")),
			ui.Box("bg-slate-800 rounded-full px-4 py-2", ui.Text("MVP / LIVE", "text-xs font-mono text-emerald-300"))),
		ui.Box("bg-slate-900 border border-slate-800 rounded-2xl p-6 gap-4 h-80",
			ui.Box("flex-row items-center justify-between",
				ui.Box("gap-1", atoms.Eyebrow("ACTIVE SIGNAL"), ui.Text(mode, "text-lg font-semibold text-indigo-300")),
				button("Switch source", "bg-slate-800 rounded-lg h-10 w-36 text-sm font-semibold",
					toggle)),
			ui.Box("flex-row gap-8 h-24 items-center",
				ui.Box("flex-1 gap-1", atoms.Label("Current count"), num(selected, "text-6xl font-bold")),
				ui.Box("flex-1 gap-1", atoms.Label("Derived: count x 2"), num(doubled, "text-5xl font-semibold text-indigo-300"))),
			ui.Box("flex-row gap-3 h-12",
				button("-  Decrement", "w-40 bg-slate-800 rounded-xl text-sm font-semibold", decrement),
				button("+  Increment", "flex-1 bg-indigo-600 rounded-xl text-base font-semibold", increment),
				button("Reset", "w-24 border border-slate-700 rounded-xl text-sm font-semibold",
					reset)),
			atoms.Label("Switch sources to edit each counter independently.")),
		ui.Box("flex-row gap-4 h-36",
			molecules.SignalMetric("DERIVED VALUE",
				ui.Text(parity, "text-3xl font-semibold text-emerald-300"), "Computed from selected signal"),
			molecules.SignalMetric("STATE A", num(count, "text-3xl font-bold"), "Independent source"),
			molecules.SignalMetric("STATE B", num(alt, "text-3xl font-bold"), "Independent source")),
		ui.Box("flex-row items-center justify-between h-12",
			ui.Text("flex  gap-4  p-6  rounded-2xl  bg-slate-900", "text-xs font-mono text-slate-500"),
			ui.Text("GO SIGNAL ENGINE", "text-xs font-mono text-indigo-400")),
	)
	return ui.Box("flex-row bg-slate-950", organisms.StudioSidebar(), main)
}
