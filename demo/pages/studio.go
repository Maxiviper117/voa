package pages

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Studio holds the reactive counter page and its lifetime.
type Studio struct {
	Root       *ui.Node
	Count, Alt *ui.Signal[int]
	Choose     *ui.Signal[bool]
	Scope      *ui.Scope
	Runtime    *ui.Runtime
}

// NewStudio builds a page with two switchable signal sources.
func NewStudio() *Studio {
	rt := ui.NewRuntime()
	s := rt.Scope()
	count := s.State(0)
	alt := s.State(10)
	choose := s.State(true)
	selected := s.Derived(func(r ui.Read) int {
		if choose.Get(r) {
			return count.Get(r)
		}
		return alt.Get(r)
	})
	doubled := s.Derived(func(r ui.Read) int { return selected.Get(r) * 2 })
	parity := s.Derived(func(r ui.Read) string {
		if selected.Get(r)%2 == 0 {
			return "Even"
		}
		return "Odd"
	})
	mode := s.Derived(func(r ui.Read) string {
		if choose.Get(r) {
			return "Counter A"
		}
		return "Counter B"
	})
	num := func(v ui.Value[int], classes string) *ui.Node {
		return s.LiveText(s.Format(v, ui.String[int]), classes)
	}
	mutate := func(delta int) {
		if choose.Peek() {
			count.Update(func(n int) int { return n + delta })
		} else {
			alt.Update(func(n int) int { return n + delta })
		}
	}
	main := ui.Box("flex-1 bg-slate-950 p-8 gap-5",
		ui.Box("flex-row items-center justify-between h-16",
			ui.Box("gap-1",
				ui.Text("Reactivity playground", "text-3xl font-semibold"),
				atoms.Label("A retained native UI, updated by typed Go signals.")),
			ui.Box("bg-slate-800 rounded-full px-4 py-2", ui.Text("MVP / LIVE", "text-xs font-mono text-emerald-300"))),
		ui.Box("bg-slate-900 border border-slate-800 rounded-2xl p-6 gap-4 h-80",
			ui.Box("flex-row items-center justify-between",
				ui.Box("gap-1", atoms.Eyebrow("ACTIVE SIGNAL"), s.LiveText(mode, "text-lg font-semibold text-indigo-300")),
				ui.Button("Switch source", "bg-slate-800 rounded-lg h-10 w-36 text-sm font-semibold",
					func() { choose.Update(func(v bool) bool { return !v }) })),
			ui.Box("flex-row gap-8 h-24 items-center",
				ui.Box("flex-1 gap-1", atoms.Label("Current count"), num(selected, "text-6xl font-bold")),
				ui.Box("flex-1 gap-1", atoms.Label("Derived: count x 2"), num(doubled, "text-5xl font-semibold text-indigo-300"))),
			ui.Box("flex-row gap-3 h-12",
				ui.Button("-  Decrement", "w-40 bg-slate-800 rounded-xl text-sm font-semibold", func() { mutate(-1) }),
				ui.Button("+  Increment", "flex-1 bg-indigo-600 rounded-xl text-base font-semibold", func() { mutate(1) }),
				ui.Button("Reset", "w-24 border border-slate-700 rounded-xl text-sm font-semibold",
					func() { rt.Batch(func() { count.Set(0); alt.Set(10); choose.Set(true) }) })),
			atoms.Label("Only subscribed labels receive new values.")),
		ui.Box("flex-row gap-4 h-36",
			molecules.SignalMetric("DERIVED VALUE",
				s.LiveText(parity, "text-3xl font-semibold text-emerald-300"), "Computed from selected signal"),
			molecules.SignalMetric("STATE A", num(count, "text-3xl font-bold"), "Independent source"),
			molecules.SignalMetric("STATE B", num(alt, "text-3xl font-bold"), "Independent source")),
		ui.Box("flex-row items-center justify-between h-12",
			ui.Text("flex  gap-4  p-6  rounded-2xl  bg-slate-900", "text-xs font-mono text-slate-500"),
			ui.Text("GO SIGNAL ENGINE", "text-xs font-mono text-indigo-400")),
	)
	return &Studio{ui.Box("flex-row bg-slate-950", organisms.StudioSidebar(), main), count, alt, choose, s, rt}
}
