package pages

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// MotionActions connects the page to the render-clock controller.
type MotionActions struct {
	Retarget, Play, Reorder, Reset func()
}

// MotionLab exposes stable layer nodes for the renderer and hit tests.
type MotionLab struct {
	Root, Spring, Drag, Timeline, Tiles *ui.Node
}

// NewMotionLab builds the retained tree once. The controller owns the tracks.
func NewMotionLab(a MotionActions) MotionLab {
	track := func(thumb *ui.Node) *ui.Node {
		return ui.Box("h-20 flex-row items-center bg-zinc-100 rounded-lg px-3", thumb)
	}
	const button = "w-36 h-10 bg-zinc-950 rounded-md text-white text-sm font-semibold"
	thumb := centerText("Spring")
	spring := organisms.MotionCard("Interruptible spring", "Retarget anytime. Momentum is preserved.",
		track(thumb), ui.Button("Retarget spring", "w-40 h-10 bg-zinc-950 text-white rounded-md text-sm font-semibold", a.Retarget),
		"Analytic damped oscillator / independent clock")

	sequence := ui.Box("flex-row h-20 gap-3")
	for _, t := range []string{"01", "02", "03"} {
		sequence.Children = append(sequence.Children, ui.Box("w-28 h-20 bg-zinc-950 rounded-lg items-center justify-center",
			ui.Text(t, "text-2xl font-semibold text-white")))
	}
	timeline := organisms.MotionCard("Staggered timeline", "Three layers, offset in time, multiple tracks.",
		sequence, ui.Button("Play sequence", button, a.Play), "Translation + opacity + scale")

	tiles := ui.Box("flex-row gap-3 h-16")
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		tiles.Children = append(tiles.Children,
			ui.Box("w-32 h-16 bg-zinc-100 border border-zinc-300 rounded-lg items-center justify-center",
				ui.Text(title, "text-sm font-semibold text-zinc-950")))
	}
	layout := organisms.MotionCard("Layout transitions", "Reorder keyed layers with FLIP offsets.",
		tiles, ui.Button("Reorder cards", button, a.Reorder), "Same node instances, animated new positions")

	drag := centerText("Drag")
	gesture := organisms.MotionCard("Gesture snap", "Drag the thumb; release with velocity.",
		track(drag), ui.Button("Reset gesture", button, a.Reset), "Pointer input + velocity-driven spring")
	root := ui.Box("bg-white p-8 gap-4",
		ui.Box("flex-row justify-between items-center h-16",
			molecules.Heading("Motion lab", "Native animation engine • render-clock driven"),
			ui.Box("flex-row items-center gap-2", ui.Icon("lucide/zap", "w-5 h-5 text-zinc-700"), atoms.Mono("SIGNAL UI / MOTION"))),
		ui.Box("flex-row gap-4 h-72", spring, timeline),
		ui.Box("flex-row gap-4 h-72", layout, gesture),
		atoms.Mono("Cached shapes and glyphs  /  No component rerender on animation ticks"))
	return MotionLab{Root: root, Spring: thumb, Drag: drag, Timeline: sequence, Tiles: tiles}
}
func centerText(x string) *ui.Node {
	return ui.Box("w-24 h-12 bg-zinc-950 rounded-md items-center justify-center", ui.Text(x, "text-sm font-semibold text-white"))
}
