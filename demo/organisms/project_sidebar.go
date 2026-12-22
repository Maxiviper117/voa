package organisms

import (
	"github.com/Maxiviper117/voa/ui"
)

// ProjectSidebar builds the navigation for the sample workspace.
func ProjectSidebar() *ui.Node {
	nav := func(name string) *ui.Node {
		return ui.Box("h-9 px-3 flex-row gap-3 items-center",
			ui.Icon("heroicons/folder", "w-5 h-5 text-zinc-500"),
			ui.Text(name, "text-sm text-zinc-700"))
	}
	return ui.Box("w-56 bg-zinc-50 border border-zinc-200 p-5 gap-4",
		ui.Box("flex-row gap-3 h-12 items-center",
			ui.Box("w-9 h-9 bg-zinc-950 rounded-lg items-center justify-center",
				ui.Icon("lucide/zap", "w-5 h-5 text-white")),
			ui.Box("gap-1",
				ui.Text("Studio", "font-semibold text-zinc-950"),
				ui.Text("Personal workspace", "text-xs text-zinc-500"))),
		ui.Text("WORKSPACE", "text-xs font-semibold text-zinc-500"),
		ui.Box("bg-zinc-200 rounded-md p-3 h-10",
			ui.Text("Projects", "text-sm font-semibold text-zinc-950")), nav("Activity"), nav("Settings"),
		ui.Box("flex-1"),
		ui.Box("border border-zinc-200 rounded-lg bg-white p-3 gap-1",
			ui.Text("Local workspace", "text-sm font-semibold text-zinc-950"),
			ui.Text("Native Go / Linux", "text-xs text-zinc-500")))
}
