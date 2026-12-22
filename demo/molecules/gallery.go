package molecules

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/ui"
)

// Heading pairs a page title with its description.
func Heading(title, description string) *ui.Node {
	return ui.Box("gap-1", ui.Text(title, "text-3xl font-semibold text-zinc-950"), atoms.Note(description))
}

// Card keeps the heading and description above arbitrary content.
func Card(gap, title, description string, children ...*ui.Node) *ui.Node {
	header := []*ui.Node{ui.Text(title, "text-lg font-semibold text-zinc-950"), atoms.Note(description)}
	return ui.Box("flex-1 bg-white rounded-xl border border-zinc-200 p-5 "+gap, append(header, children...)...)
}

// Row aligns controls horizontally.
func Row(gap string, children ...*ui.Node) *ui.Node {
	return ui.Box("flex-row items-center "+gap, children...)
}

// Outline returns fresh overrides so callers can customize individual controls.
func Outline() ui.ControlOptions {
	return ui.ControlOptions{Styles: ui.Styles{Instance: ui.Classes{"root": "bg-white text-zinc-950 border-zinc-300 hover:bg-zinc-100"}}}
}
