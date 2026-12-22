package templates

import (
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

// Gallery composes rows of panels into a single focus scope.
func Gallery(classes string, header []*ui.Node, rows [][]organisms.Panel, footer ...*ui.Node) *ui.FocusScope {
	children := make([]*ui.Node, 0, len(header)+len(rows)+len(footer))
	children = append(children, header...)
	var controls []*ui.Control
	for _, panels := range rows {
		row := ui.Box("flex-row gap-4")
		for _, panel := range panels {
			row.Children = append(row.Children, panel.Root)
			controls = append(controls, panel.Controls...)
		}
		children = append(children, row)
	}
	children = append(children, footer...)
	return ui.NewFocusScope(ui.Box(classes, children...), controls...)
}
