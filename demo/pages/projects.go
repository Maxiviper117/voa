package pages

import (
	"github.com/Maxiviper117/voa/demo/molecules"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Projects binds the workspace view selector to the directory heading.
func Projects(s *ui.Scope) (*ui.Node, *ui.Signal[string]) {
	view := s.State("All projects")
	body := ui.Box("flex-1 bg-white p-8 gap-5",
		ui.Box("flex-row items-center justify-between h-16",
			molecules.Heading("Projects", "Manage your work and track progress across projects."),
			ui.Button("+ New project", "w-36 h-10 bg-zinc-950 text-white rounded-md text-sm font-semibold",
				func() { view.Set("New project requested") })),
		ui.Box("flex-row gap-4 h-32",
			molecules.ProjectMetric("Total projects", "12", "Across your workspace"),
			molecules.ProjectMetric("In progress", "5", "Active this week"),
			molecules.ProjectMetric("Completed", "7", "Ready for review")),
		ui.Box("flex-row items-center justify-between h-12",
			ui.Box("flex-row gap-3 h-10 items-center",
				ui.Button("All projects", "h-9 w-28 bg-zinc-950 text-white rounded-md text-sm",
					func() { view.Set("All projects") }),
				ui.Button("Active view", "h-9 w-28 border border-zinc-200 bg-white text-zinc-950 rounded-md text-sm",
					func() { view.Set("Active view") })),
			ui.Box("border border-zinc-200 rounded-md flex-row gap-2 h-9 px-3 items-center",
				ui.Icon("lucide/search", "w-4 h-4 text-zinc-500"),
				ui.Text("Find projects", "w-40 text-sm text-zinc-500"))),
		ui.Box("bg-white rounded-xl border border-zinc-200 p-4 gap-2",
			ui.Box("flex-row items-center justify-between h-10",
				s.LiveText(view, "text-lg font-semibold text-zinc-950"),
				ui.Text("PROJECT DIRECTORY", "text-xs font-mono text-zinc-500")),
			molecules.ProjectRow("Voa", "Native UI framework", "Alex", "In progress"),
			molecules.ProjectRow("Render engine", "Retained display list", "Alex", "In progress"),
			molecules.ProjectRow("UI primitives", "Utility-first styling", "Design", "Review"),
			molecules.ProjectRow("Text engine", "Glyph atlas and shaping", "Engineering", "Done")),
		ui.Box("flex-row items-center justify-between h-10",
			ui.Text("Showing 4 of 12 projects", "text-xs text-zinc-500"),
			ui.Box("flex-row gap-2 items-center",
				ui.Icon("heroicons/check", "w-4 h-4 text-zinc-700"),
				ui.Text("Native / no webview", "text-xs text-zinc-500"))))
	return ui.Box("flex-row bg-white", organisms.ProjectSidebar(), body), view
}
