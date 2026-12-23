package molecules

import (
	"github.com/Maxiviper117/voa/demo/atoms"
	"github.com/Maxiviper117/voa/ui"
)

// SignalMetric shows a reactive value with a caption.
func SignalMetric(title string, value *ui.Node, desc string) *ui.Node {
	return ui.Box("flex-1 bg-slate-900 border border-slate-800 rounded-2xl p-5 gap-2",
		atoms.Eyebrow(title), value,
		atoms.Label(desc))
}

// IconSample pairs a tinted mask with its source label.
func IconSample(name, label, col string) *ui.Node {
	return ui.Box("flex-1 h-24 rounded-xl border border-slate-700 p-3 items-center gap-2",
		ui.Icon(name, "w-8 h-8 "+col),
		ui.Text(label, "text-xs font-mono text-slate-400"))
}

// ProjectMetric presents one project count.
func ProjectMetric(title, value, desc string) *ui.Node {
	return ui.Box("flex-1 bg-white border border-zinc-200 rounded-xl p-5 gap-2",
		ui.Text(title, "text-sm font-semibold text-zinc-700"),
		ui.Text(value, "text-3xl font-semibold text-zinc-950"),
		ui.Text(desc, "text-xs text-zinc-500"))
}

// ProjectRow displays a project with its owner and status.
func ProjectRow(name, sub, owner, status string) *ui.Node {
	return ui.Box("flex-row items-center px-4 gap-3 h-16 border border-zinc-200 rounded-md bg-white",
		ui.Box("w-9 h-9 bg-zinc-100 rounded-md items-center justify-center",
			ui.Icon("heroicons/folder", "w-5 h-5 text-zinc-700")),
		ui.Box("flex-1 gap-1",
			ui.Text(name, "text-sm font-semibold text-zinc-950"),
			ui.Text(sub, "text-xs text-zinc-500")),
		ui.Text(owner, "w-28 text-sm text-zinc-600"), projectTag(status))
}
func projectTag(t string) *ui.Node {
	return ui.Box("w-28 items-center bg-zinc-100 border border-zinc-200 rounded-md px-3 py-1",
		ui.Text(t, "text-xs font-semibold text-zinc-700"))
}
