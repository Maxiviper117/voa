package main

import (
	"flag"
	"fmt"
	"github.com/Maxiviper117/voa/ui"
	"log"
	"os"
	"path/filepath"
)

type Demo struct {
	Root       *ui.Node
	Count, Alt *ui.Signal[int]
	Choose     *ui.Signal[bool]
	Scope      *ui.Scope
	Runtime    *ui.Runtime
}

func Build() *Demo {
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
	caption := func(t string) *ui.Node { return ui.Text(t, "text-xs font-semibold text-slate-400") }
	label := func(t string) *ui.Node { return ui.Text(t, "text-sm text-slate-400") }
	sidebar := ui.Box("w-56 p-6 gap-6 bg-slate-900",
		ui.Box("flex-row items-center gap-3 h-12",
			ui.Box("w-10 h-10 bg-indigo-600 rounded-xl items-center", ui.Text("S", "text-xl font-bold h-10")),
			ui.Box("gap-1", ui.Text("Voa", "font-semibold text-lg"), ui.Text("NATIVE / GO", "text-xs text-slate-400 font-mono"))),
		caption("WORKSPACE"),
		ui.Box("bg-slate-800 rounded-lg p-3 h-[48px]", ui.Text("Overview", "font-semibold text-indigo-300")),
		ui.Box("px-3 gap-4", label("Reactive state"), label("Utility classes"), label("Native rendering")),
		ui.Box("flex-1"),
		ui.Box("border border-slate-700 rounded-xl p-3 gap-2",
			ui.Text("Runtime ready", "text-sm font-semibold text-emerald-300"),
			ui.Text("SDL2 + Cairo", "text-xs font-mono text-slate-400"),
			ui.Text("No webview", "text-xs text-slate-400")),
	)
	metric := func(title string, value *ui.Node, desc string) *ui.Node {
		return ui.Box("flex-1 bg-slate-900 border border-slate-800 rounded-2xl p-5 gap-2", caption(title), value, label(desc))
	}
	main := ui.Box("flex-1 bg-slate-950 p-8 gap-5",
		ui.Box("flex-row items-center justify-between h-16",
			ui.Box("gap-1", ui.Text("Reactivity playground", "text-3xl font-semibold"), label("A retained native UI, updated by typed Go signals.")),
			ui.Box("bg-slate-800 rounded-full px-4 py-2", ui.Text("MVP / LIVE", "text-xs font-mono text-emerald-300"))),
		ui.Box("bg-slate-900 border border-slate-800 rounded-2xl p-6 gap-4 h-80",
			ui.Box("flex-row items-center justify-between",
				ui.Box("gap-1", caption("ACTIVE SIGNAL"), s.LiveText(mode, "text-lg font-semibold text-indigo-300")),
				ui.Button("Switch source", "bg-slate-800 rounded-lg h-10 w-36 text-sm font-semibold", func() { choose.Update(func(v bool) bool { return !v }) })),
			ui.Box("flex-row gap-8 h-24 items-center",
				ui.Box("flex-1 gap-1", label("Current count"), num(selected, "text-6xl font-bold")),
				ui.Box("flex-1 gap-1", label("Derived: count x 2"), num(doubled, "text-5xl font-semibold text-indigo-300"))),
			ui.Box("flex-row gap-3 h-12",
				ui.Button("-  Decrement", "w-40 bg-slate-800 rounded-xl text-sm font-semibold", func() { mutate(-1) }),
				ui.Button("+  Increment", "flex-1 bg-indigo-600 rounded-xl text-base font-semibold", func() { mutate(1) }),
				ui.Button("Reset", "w-24 border border-slate-700 rounded-xl text-sm font-semibold", func() { rt.Batch(func() { count.Set(0); alt.Set(10); choose.Set(true) }) })),
			ui.Text("Only subscribed labels receive new values.", "text-sm text-slate-400")),
		ui.Box("flex-row gap-4 h-36",
			metric("DERIVED VALUE", s.LiveText(parity, "text-3xl font-semibold text-emerald-300"), "Computed from selected signal"),
			metric("STATE A", num(count, "text-3xl font-bold"), "Independent source"),
			metric("STATE B", num(alt, "text-3xl font-bold"), "Independent source")),
		ui.Box("flex-row items-center justify-between h-12",
			ui.Text("flex  gap-4  p-6  rounded-2xl  bg-slate-900", "text-xs font-mono text-slate-500"),
			ui.Text("GO SIGNAL ENGINE", "text-xs font-mono text-indigo-400")),
	)
	return &Demo{ui.Box("flex-row bg-slate-950", sidebar, main), count, alt, choose, s, rt}
}
func main() {
	capture := flag.String("capture", "", "capture directory; run real SDL click events and exit")
	flag.Parse()
	d := Build()
	defer d.Scope.Dispose()
	w, err := ui.Open("Voa - Reactivity playground", 1160, 700)
	if err != nil {
		log.Fatal(err)
	}
	defer w.Close()
	if err = w.Present(d.Root, ""); err != nil {
		log.Fatal(err)
	}
	if *capture != "" {
		if err = os.MkdirAll(*capture, 0755); err != nil {
			log.Fatal(err)
		}
		shot := func(name string) {
			if err := w.Present(d.Root, filepath.Join(*capture, name)); err != nil {
				log.Fatal(err)
			}
		}
		click := func(name string) {
			if err := w.ClickEvent(d.Root, name); err != nil {
				log.Fatal(err)
			}
			if err := w.Present(d.Root, ""); err != nil {
				log.Fatal(err)
			}
		}
		shot("before.png")
		p := d.Runtime.Patches
		for i := 0; i < 3; i++ {
			click("+  Increment")
		}
		if d.Count.Peek() != 3 || d.Root.Find("6") == nil || d.Root.Find("Odd") == nil {
			log.Fatal("native event failed to propagate")
		}
		shot("signal-ui.png")
		fmt.Printf("Three native queued clicks: count=%d, derived=6, parity=Odd, changed labels=%d, stable root=%p\n", d.Count.Peek(), d.Runtime.Patches-p, d.Root)
		click("Switch source")
		if d.Root.Find("20") == nil || d.Root.Find("Counter B") == nil {
			log.Fatal("dynamic source did not switch")
		}
		click("+  Increment")
		if d.Alt.Peek() != 11 || d.Count.Peek() != 3 || d.Root.Find("22") == nil {
			log.Fatal("wrong source updated")
		}
		click("Reset")
		if d.Count.Peek() != 0 || d.Alt.Peek() != 10 || !d.Choose.Peek() {
			log.Fatal("reset failed")
		}
		fmt.Println("Dynamic dependencies and reset verified through SDL events.")
		return
	}
	for {
		kind, changed := w.Event(d.Root, 100)
		if kind == 1 {
			return
		}
		if changed {
			if err := w.Present(d.Root, ""); err != nil {
				log.Fatal(err)
			}
		}
	}
}
