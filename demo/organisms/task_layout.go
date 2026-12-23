package organisms

import (
	"fmt"
	"github.com/Maxiviper117/voa/ui"
)

// TaskTitle supplies identical sample records to the app and renderer fixture.
func TaskTitle(id int) string {
	titles := []string{"Design signals lifecycle", "Add retained native view tree", "Verify keyed list reconciliation", "Measure dirty rectangle uploads", "Implement keyboard focus", "Test cancellation and cleanup", "Design GPU composition path", "Build utility class parser", "Capture real native screen", "Write regression tests"}

	if id > 0 && id <= len(titles) {
		return titles[id-1]
	}
	return fmt.Sprintf("Task %04d", id)
}

// TaskLayout surrounds the visible task page with its navigation controls.
func TaskLayout(list, page *ui.Node, button func(string, string) *ui.Node) *ui.Node {
	side := ui.Box("w-52 p-6 bg-slate-900 gap-6", ui.Text("Voa", "text-2xl font-bold"), ui.Text("TASK MANAGER", "text-xs font-mono text-indigo-300"),
		ui.Box("bg-slate-800 p-3 rounded-xl", ui.Text("Workspace", "text-base font-semibold")), ui.Text("1,000 retained keys", "text-sm text-slate-400"), ui.Box("flex-1"), ui.Text("Native rendering", "text-sm text-emerald-300"), ui.Text("Go / SDL2", "text-xs font-mono text-slate-400"))
	header := ui.Box("flex-row items-center justify-between h-16", ui.Box("gap-1", ui.Text("Task workspace", "text-3xl font-bold"), ui.Text("Edit a title, check a task or filter the keyed list.", "text-sm text-slate-400")), ui.Box("bg-slate-800 rounded-full px-4 py-2", ui.Text("1,000 ROW FIXTURE", "text-xs font-mono text-indigo-300")))
	toolbar := ui.Box("flex-row gap-3 h-10 items-center", button("All tasks", "w-28 h-9 bg-indigo-600 rounded-lg font-semibold text-sm"), button("Open only", "w-28 h-9 bg-slate-800 rounded-lg text-sm font-semibold"), ui.Box("flex-1"), button("Previous", "w-24 h-9 bg-slate-800 rounded-lg text-sm"), button("Next", "w-20 h-9 bg-slate-800 rounded-lg text-sm"))
	cols := ui.Box("flex-row items-center gap-3 h-8 px-3", ui.Text("DONE", "w-16 text-xs font-semibold text-slate-400"), ui.Text("TASK / EDITABLE NAME", "flex-1 text-xs font-semibold text-slate-400"), ui.Text("STATUS", "w-24 text-xs font-semibold text-slate-400"))
	body := ui.Box("flex-1 bg-slate-950 p-6 gap-4", header, toolbar, cols, list, ui.Box("flex-row justify-between items-center h-8", page, ui.Text("Tab: focus next / Backspace: edit", "text-xs text-slate-500")))
	return ui.Box("flex-row bg-slate-950", side, body)
}
