package organisms

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/ui"
)

// StudioSidebar describes the signal playground and its renderer.
func StudioSidebar() *ui.Node {
	return ui.Box("w-56 p-6 gap-6 bg-slate-900",
		ui.Box("flex-row items-center gap-3 h-12",
			ui.Box("w-10 h-10 bg-indigo-600 rounded-xl items-center", ui.Text("S", "text-xl font-bold h-10")),
			ui.Box("gap-1", ui.Text("Voa", "font-semibold text-lg"), ui.Text("NATIVE / GO", "text-xs text-slate-400 font-mono"))),
		atoms.Eyebrow("WORKSPACE"),
		ui.Box("bg-slate-800 rounded-lg p-3 h-[48px]", ui.Text("Overview", "font-semibold text-indigo-300")),
		ui.Box("px-3 gap-4", atoms.Label("Reactive state"), atoms.Label("Utility classes"), atoms.Label("Native rendering")),
		ui.Box("flex-1"),
		ui.Box("border border-slate-700 rounded-xl p-3 gap-2",
			ui.Text("Runtime ready", "text-sm font-semibold text-emerald-300"),
			ui.Text("SDL2 + Cairo", "text-xs font-mono text-slate-400"),
			ui.Text("No webview", "text-xs text-slate-400")),
	)
}
