package organisms

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/ui"
)

// MotionCard puts one animation sample and its action in a fixed-height panel.
func MotionCard(title, description string, sample, action *ui.Node, legend string) *ui.Node {
	return ui.Box("flex-1 h-72 bg-white border border-zinc-200 rounded-xl p-5 gap-3",
		ui.Text(title, "text-xl font-semibold text-zinc-950"), atoms.Note(description),
		sample, ui.Box("flex-row", action), atoms.Note(legend))
}
