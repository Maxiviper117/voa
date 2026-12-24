package pages

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/ui"
)

// Typography exposes the sample signal so the benchmark can exercise cache reuse.
func Typography(s *ui.Scope) (*ui.Node, *ui.Signal[string]) {
	text := s.State("0123456789")
	dynamic := s.LiveText(text, "text-4xl font-mono text-white")
	accent := ui.Icon("lucide/zap", "w-8 h-8 text-indigo-300")
	root := ui.Box("bg-slate-950 p-8 gap-5",
		ui.Box("flex-row justify-between items-center h-16",
			ui.Box("gap-1",
				ui.Text("Typography lab", "text-3xl font-semibold"),
				atoms.Label("HarfBuzz shaping / reusable glyph and SVG masks")),
			ui.Box("flex-row gap-2 items-center",
				ui.Icon("lucide/zap", "w-6 h-6 text-indigo-300"),
				ui.Text("ATLAS RENDERER", "text-xs font-mono text-indigo-300"))),
		ui.Box("flex-row gap-4 h-52",
			ui.Box("flex-1 bg-slate-900 rounded-2xl border border-slate-800 p-6 gap-3",
				atoms.Eyebrow("TYPE SPECIMEN"),
				ui.Text("Aa  office", "text-5xl font-semibold"),
				ui.Text("Affinity & efficiency", "text-2xl text-slate-300"),
				atoms.Label("Small labels stay crisp at 14px.")),
			ui.Box("flex-1 bg-slate-900 rounded-2xl border border-slate-800 p-6 gap-3",
				atoms.Eyebrow("SCRIPT AND SYMBOLS"),
				ui.Text("Olá, café — ação", "text-2xl"),
				ui.Text("Γειά σου  Ωμέγα", "text-2xl text-indigo-300"),
				ui.Text("مرحبا بالعالم", "text-2xl"),
				ui.Text("Mixed-script shaping with installed font fallback.", "text-xs text-slate-400"))),
		ui.Box("bg-slate-900 rounded-2xl border border-slate-800 p-5 gap-3 h-44",
			ui.Box("flex-row justify-between items-center",
				atoms.Eyebrow("LIVE GLYPH CACHE"),
				ui.Button("Change sample", "h-9 w-36 bg-indigo-600 rounded-lg text-sm font-semibold",
					func() {
						if text.Peek() == "0123456789" {
							text.Set("9876543210")
						} else {
							text.Set("0123456789")
						}
					})), dynamic, atoms.Label("Reorder the same digits: no new glyph masks need uploading.")),
		ui.Box("gap-3",
			ui.Box("flex-row justify-between items-center h-8",
				ui.Text("SVG icon packs", "text-xl font-semibold"),
				atoms.Label("Same mask, different tint")),
			ui.Box("flex-row gap-3 h-24",
				molecules.IconSample("lucide/search", "Lucide / Search", "text-slate-100"),
				molecules.IconSample("lucide/zap", "Lucide / Zap", "text-indigo-300"),
				molecules.IconSample("heroicons/check", "Heroicons / Check", "text-emerald-300"),
				molecules.IconSample("heroicons/folder", "Heroicons / Folder", "text-slate-100"),
				ui.Box("flex-1 border border-slate-700 rounded-xl p-3 items-center gap-1", accent,
					ui.Button("Recolor", "h-8 w-24 bg-slate-800 rounded-lg text-xs",
						func() {
							if accent.Style.FG == ui.Color(0xa5b4fc) {
								accent.Style.FG = ui.Color(0x34d399)
							} else {
								accent.Style.FG = ui.Color(0xa5b4fc)
							}
						})))))
	return root, text
}
