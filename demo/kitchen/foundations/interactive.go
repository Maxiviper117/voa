package foundations

import (
	"fmt"
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/kitchen/layout"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"time"
)

func slots(s *ui.Scope, v *organisms.Preferences) organisms.Panel {
	custom := ui.Checkbox(s, "Round indicator", v.Custom, ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"control": "size-6 rounded-full checked:bg-indigo-600 checked:border-indigo-600", "indicator": "size-4"}}})
	plain := ui.Checkbox(s, "Default indicator", v.Custom, ui.ControlOptions{})
	unstyled := ui.ActionButton(s, "Toggle with custom styles", func() { v.Custom.Set(!v.Custom.Peek()) }, ui.ControlOptions{Styles: ui.Styles{Unstyled: true, Instance: ui.Classes{"root": "bg-indigo-600 hover:bg-indigo-500 text-white rounded-full focus-visible:ring-2 focus-visible:ring-indigo-300"}}})
	return layout.Preview("One value, three views", "Default, slot override and unstyled base", plain, custom, unstyled)
}
func projection(s *ui.Scope) organisms.Panel {
	value := s.State(25)
	source := ui.Slider(s, "Source value", value, ui.ControlOptions{})
	derived := s.Format(value, func(n int) string { return fmt.Sprintf("%d  x  2  =  %d", n, n*2) })
	signals := layout.Readout(layout.Preview("Signal projection", "One source drives two independent views.", source), "DERIVED VALUE", s.LiveText(derived, "text-2xl text-indigo-600"))
	meter := ui.Box("h-3 bg-indigo-500 rounded-md")
	signals.Root.Children = append(signals.Root.Children, ui.Box("flex-row h-3 bg-zinc-100 rounded-md", meter))
	s.Effect(func(r ui.Read) { meter.Style.W = float64(value.Get(r)) * 4 })
	return signals
}

func spacing(s *ui.Scope) organisms.Panel {
	gap := s.State(40)
	c := ui.Slider(s, "Spacing", gap, ui.ControlOptions{})
	p := layout.Preview("Row layout", "Fixed sides and a growing center", c)
	row := ui.Box("flex-row h-20")
	for _, pair := range [][2]string{{"w-20", "80 px"}, {"flex-1", "flex-1"}, {"w-20", "80 px"}} {
		row.Children = append(row.Children, ui.Box(pair[0]+" bg-indigo-600 rounded-md justify-center items-center", ui.Text(pair[1], "text-sm text-white")))
	}
	s.Effect(func(r ui.Read) { row.Style.Gap = float64(gap.Get(r)) * .4 })
	p.Root.Children = append(p.Root.Children, row, s.LiveText(s.Format(gap, func(n int) string { return fmt.Sprintf("Gap  %.1f px", float64(n)*.4) }), "text-sm font-mono text-zinc-600"))
	return p
}

// Scrubbing evaluates a deterministic time sample without a second animation loop.
func tracks(s *ui.Scope) organisms.Panel {
	clock := s.State(30)
	slider := ui.Slider(s, "Progress", clock, ui.ControlOptions{})
	p := layout.Preview("Transition sampler", "One second of motion", slider)
	p.Root.Children = append(p.Root.Children, s.LiveText(s.Format(clock, func(n int) string { return fmt.Sprintf("%d ms", 10*n) }), "text-sm font-mono text-zinc-600"))
	var bars []*ui.Node
	for _, name := range []string{"Spring", "Linear", "Ease in / out"} {
		bar := ui.Box("h-6 bg-indigo-600 rounded-md")
		bars = append(bars, bar)
		p.Root.Children = append(p.Root.Children, atoms.Caption(name), ui.Box("flex-row bg-zinc-100 h-6 rounded-md", bar))
	}
	s.Effect(func(r ui.Read) {
		e := motion.New()
		tracks := []*motion.Track{e.Track(0), e.Track(0), e.Track(0)}
		tracks[0].To(1, motion.DefaultSpring)
		tracks[1].Tween(1, 800*time.Millisecond, motion.Linear)
		tracks[2].Tween(1, 800*time.Millisecond, motion.EaseInOut)
		e.AdvanceTo(time.Duration(clock.Get(r)) * 10 * time.Millisecond)
		for i, t := range tracks {
			bars[i].Style.W = 360 * t.Value()
		}
	})
	return p
}
