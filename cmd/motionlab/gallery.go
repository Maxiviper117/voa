package main

import (
	"fmt"
	"time"

	"github.com/Maxiviper117/voa/demo/pages"
	"github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
)

const more = "More motions"
const back = "Basics"
const all = "Play all"

type study struct {
	title, caption string
	play           func(render.Layer, int)
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }
func to(at, length int, value float64) motion.Cue {
	return motion.Cue{After: ms(at), Duration: ms(length), Target: value, Ease: motion.EaseInOut}
}

var studies = []study{
	{"Wave", "A traveling vertical pulse", func(l render.Layer, i int) {
		d := i * 140
		l.Y.Timeline(to(d, 220, -18), to(d+220, 300, 14), to(d+520, 260, 0))
	}},
	{"Ripple", "Scale spreads from the center", func(l render.Layer, i int) {
		d := 160
		if i == 1 {
			d = 0
		}
		l.Scale.Timeline(to(d, 280, 1.5), to(d+280, 350, .65), to(d+630, 220, 1))
	}},
	{"Bounce", "Three diminishing rebounds", func(l render.Layer, i int) {
		d := i * 100
		l.Y.Timeline(to(d, 200, 20), to(d+200, 220, -17), to(d+420, 180, 20), to(d+600, 150, -5), to(d+750, 140, 20), to(d+890, 200, 0))
	}},
	{"Shake", "A decaying error signal", func(l render.Layer, i int) {
		l.X.Timeline(to(0, 70, -12), to(70, 120, 12), to(190, 110, -9), to(300, 100, 6), to(400, 90, -3), to(490, 80, 0))
	}},
	{"Cross paths", "Arcs swap the outside dots", func(l render.Layer, i int) {
		dir := float64(1 - i)
		l.X.Timeline(to(0, 580, 80*dir), to(750, 580, 0))
		l.Y.Timeline(to(0, 240, -22*dir), to(340, 240, 0), to(750, 240, 22*dir), to(1090, 240, 0))
		if i == 1 {
			l.Scale.Timeline(to(0, 240, .55), to(1100, 230, 1))
		}
	}},
	{"Elastic fan", "Spring out and regroup", func(l render.Layer, i int) {
		spring := motion.Spring{Stiffness: 210, Damping: 10, Mass: 1}
		l.X.Timeline(motion.Cue{Target: 31 * float64(i-1), Spring: &spring}, motion.Cue{After: ms(820), Spring: &spring})
		if i == 1 {
			l.Scale.Timeline(to(0, 380, 1.5), to(820, 380, 1))
		}
	}},
	{"Dissolve", "Fade out, then back in reverse", func(l render.Layer, i int) {
		l.Opacity.Timeline(to(i*150, 280, .06), to(660+(2-i)*150, 320, 1))
	}},
	{"Cascade", "Drop in with staggered springs", func(l render.Layer, i int) {
		l.Y.Set(-21)
		l.Opacity.Set(0)
		l.Y.Timeline(motion.Cue{After: ms(i * 180), Spring: &motion.DefaultSpring})
		l.Opacity.Timeline(to(i*180, 300, 1))
	}},
	{"Easing race", "Linear, ease out, ease in-out", func(l render.Layer, i int) {
		l.Y.Set(20)
		l.Y.Timeline(motion.Cue{Duration: ms(900), Target: -20, Ease: []motion.Ease{motion.Linear, motion.EaseOut, motion.EaseInOut}[i]}, to(1050, 350, 0))
	}},
	{"Heartbeat", "Two quick beats and a rest", func(l render.Layer, i int) {
		l.Scale.Timeline(to(0, 130, 1.35), to(130, 140, 1), to(270, 170, 1.55), to(440, 380, 1))
	}},
	{"Spotlight", "Pass focus from left to right", func(l render.Layer, i int) {
		l.Opacity.Set(.18)
		l.Scale.Set(.7)
		d := i * 360
		l.Scale.Timeline(to(d, 180, 1.4), to(d+240, 180, .7), to(1200, 220, 1))
		l.Opacity.Timeline(to(d, 180, 1), to(d+240, 180, .18), to(1200, 220, 1))
	}},
	{"Fold away", "Shrink, slide and unfold", func(l render.Layer, i int) {
		l.X.Timeline(to(0, 440, 40*float64(1-i)), to(700, 440, 0))
		l.Scale.Timeline(to(0, 440, .18), to(700, 440, 1))
	}},
}

func studyKey(i, j int) string { return fmt.Sprintf("study-%d-%d", i, j) }

func newInteractiveApp() *app {
	a := newApp()
	basics := a.page.Root
	var gallery *ui.Node
	button := func(label, key, style string, fn func()) *ui.Node {
		n := ui.Button(label, style, fn)
		a.tags[n] = ui.Binding{Action: key}
		a.actions[key] = n.Action
		return n
	}
	const dark = "w-40 h-10 rounded-md bg-zinc-950 text-white text-sm font-semibold"
	const light = "w-24 h-10 rounded-md bg-zinc-100 text-zinc-950 text-sm font-semibold"
	basics.Children[0].Children[1] = button(fmt.Sprintf("%d more motions", len(studies)), more, dark, func() {
		a.page.Root = gallery
		a.pending = changes{layout: true, study: all}
		a.gesture = newGesture()
	})
	samples := make([]pages.MotionPreview, len(studies))
	for i, s := range studies {
		samples[i] = pages.MotionPreview{Title: s.title, Caption: s.caption, Play: button("Play", s.title, "w-16 h-8 rounded-md bg-zinc-950 text-white text-xs font-semibold", func() { a.pending.study = s.title })}
	}
	gallery = pages.MotionGallery(samples, button(back, back, light, func() {
		a.page.Root = basics
		a.right = false
		a.pending = changes{layout: true}
	}), button(all, all, dark, func() { a.pending.study = all }))
	for i, s := range samples {
		for j, n := range s.Layers {
			a.tags[n] = ui.Binding{Key: studyKey(i, j), Row: true}
		}
	}
	return a
}

func (s study) replay(layer render.Layer, j int) {
	layer.X.Set(0)
	layer.Y.Set(0)
	layer.Scale.Set(1)
	layer.Opacity.Set(1)
	s.play(layer, j)
}

func (l *lab) playStudy(name string) {
	for i, s := range studies {
		if name != all && name != s.title {
			continue
		}
		for j := 0; j < 3; j++ {
			s.replay(l.Layer(studyKey(i, j)), j)
		}
	}
}
