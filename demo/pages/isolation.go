package pages

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Isolation holds the render-owned nodes that the benchmark updates.
type Isolation struct {
	Root, Phase, Thumb, Spinner, Trigger *ui.Node
}

// NewIsolation wires the button to a caller-supplied application job.
func NewIsolation(requestStall func()) Isolation {
	phaseLabel := ui.Text("READY", "text-3xl font-semibold text-zinc-950")
	thumb := ui.Box("w-28 h-16 bg-zinc-950 rounded-lg items-center justify-center",
		ui.Text("Motion", "text-sm font-semibold text-white"))
	spinner := ui.Box("w-16 h-16 bg-zinc-950 rounded-lg items-center justify-center", ui.Icon("lucide/zap", "w-8 h-8 text-white"))
	trigger := ui.Button("Block app for 1.2s", "w-48 h-10 bg-zinc-950 rounded-md text-white text-sm font-semibold", requestStall)
	card := func(title string, value *ui.Node, description string) *ui.Node {
		return ui.Box("flex-1 h-36 border border-zinc-200 bg-white rounded-xl p-5 gap-2",
			ui.Text(title, "text-sm font-semibold text-zinc-600"), value,
			atoms.Note(description))
	}
	root := ui.Box("bg-white p-8 gap-5",
		molecules.Heading("Render thread isolation", "Application state and rendering run on different OS threads."),
		ui.Box("flex-row gap-4 h-36", card("APPLICATION THREAD", phaseLabel, "Deliberate CPU-bound stall"), card("RENDER THREAD",
			ui.Text("RUNNING", "text-3xl font-semibold text-zinc-950"), "Independent native frame clock")),
		ui.Box("border border-zinc-200 rounded-xl p-5 gap-4 h-[304px]",
			ui.Text("Render-owned animation", "text-xl font-semibold text-zinc-950"),
			atoms.Note("The moving layer and spinner continue when the app thread is blocked."),
			ui.Box("flex-row h-24 items-center px-3 bg-zinc-100 rounded-lg", thumb),
			ui.Box("flex-row justify-between items-center", trigger, spinner)),
		ui.Box("border border-zinc-200 p-4 rounded-lg gap-2",
			ui.Text("One-slot immutable mailbox", "text-lg font-semibold text-zinc-950"),
			ui.Text("No shared mutable scene. No app-thread lock in the renderer. Stale revisions are rejected.", "text-sm text-zinc-500")),
		atoms.Mono("120 HZ TARGET / OPENGL / GLYPH ATLAS"))

	return Isolation{Root: root, Phase: phaseLabel, Thumb: thumb, Spinner: spinner, Trigger: trigger}
}
