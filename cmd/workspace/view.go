package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/ui"
)

func change(old, text string, back bool) string {
	r := []rune(old)
	if back {
		if len(r) > 0 {
			r = r[:len(r)-1]
		}
		return string(r)
	}
	r = append(r, []rune(strings.ReplaceAll(text, "\n", ""))...)
	return string(r[:min(32, len(r))])
}

type row struct {
	ID       int
	Title    string
	Selected bool
}
type pageState struct {
	List                           app.Mount
	Editor                         app.Child[int, editor]
	Query, Filter, Status          string
	Focus, Offset, Total, Count    int
	Token                          uint64
	Compact, Pending, ShowSettings bool
	Rows                           [pageSize]row
}

func projectPage(m model) pageState {
	rows := m.visible()
	s := pageState{List: m.List, Editor: m.Editor, Query: m.Query, Filter: m.Filter, Status: m.Status, Focus: m.Focus, Offset: m.Offset, Total: len(rows), Count: len(m.Selected), Token: m.Token, Compact: m.Compact, Pending: m.Pending, ShowSettings: m.ShowSettings}
	s.Editor.Model.Title = ""
	for i, id := range rows[m.Offset:min(len(rows), m.Offset+pageSize)] {
		s.Rows[i] = row{id, m.Titles[id], m.Selected[id]}
	}
	return s
}
func (m pageState) edit(e edit) message { return model{List: m.List, Editor: m.Editor}.edit(e) }
func page(v *app.View[message], m pageState) *ui.Node {
	count := fmt.Sprintf("%d selected", m.Count)
	const light = "w-28 h-10 bg-zinc-100 text-sm font-semibold rounded-lg text-zinc-950"
	const dark = "w-28 h-10 bg-zinc-950 text-sm font-semibold rounded-lg text-white"
	const note = "text-sm text-zinc-500"
	const heading = "text-xl font-semibold text-zinc-950"
	button := func(key, label, class string, msg message) *ui.Node {
		owner := app.Root()
		if msg.Kind == "edit" {
			owner = m.Editor.ID
		}
		return v.ActionAt(owner, key, ui.Button(label, class, nil), msg)
	}
	input := func(id int, key, text string) *ui.Node {
		cls := "h-10 px-3 border border-zinc-300 rounded-lg text-sm text-zinc-950 bg-white"
		if m.Focus == id {
			cls += " border-blue-600"
		}
		owner := m.List
		if id == 2 {
			owner = m.Editor.ID
		}
		return v.ActionAt(owner, key, ui.Editor(text, cls, m.Focus == id), message{Kind: "focus", ID: id})
	}
	if m.Focus != 0 {
		v.Focus(ui.KeyRef{ID: m.Focus, Epoch: m.Token}, m.Token, func(text string, back bool) message {
			if m.Focus == 1 {
				return message{Kind: "query", Text: change(m.Query, text, back)}
			}
			kind := "insert"
			if back {
				kind = "delete"
			}
			return m.edit(edit{Kind: kind, Text: text})
		})
	}

	list := ui.Box("flex-1 gap-2")
	label := "Selected"
	if m.Filter != "" {
		label = "All projects"
	}
	status := fmt.Sprintf("%d–%d of %d", min(m.Offset+1, m.Total), min(m.Offset+pageSize, m.Total), m.Total)
	if m.Pending {
		status = "Searching…"
	}
	list.Children = append(list.Children, ui.Text("Find a project", note), input(1, "search", m.Query),
		ui.Box("flex-row h-10 gap-3 items-center", button("filter", label, light, message{Kind: "filter"}), button("undo", "Undo select", light, message{Kind: "undo"}), ui.Text(count, note)))
	for _, r := range m.Rows {
		if r.ID == 0 {
			break
		}
		id := r.ID
		key := strconv.Itoa(id)
		mark, style := "+", "w-10 h-8 rounded-md bg-zinc-100 text-zinc-950"
		if r.Selected {
			mark = "x"
			style = "w-10 h-8 rounded-md bg-blue-600 text-white"
		}
		bg := "bg-zinc-100 text-zinc-950"
		if m.Editor.Props == id {
			bg = "bg-zinc-950 text-white"
		}
		height := "h-10"
		if m.Compact {
			height = "h-8"
		}
		row := ui.Box("flex-row gap-2 items-center "+height,
			button("row"+key+"/select", mark, style, message{Kind: "select", ID: id}),
			button("row"+key+"/open", r.Title, "flex-1 rounded-md text-sm font-semibold "+height+" "+bg, message{Kind: "open", ID: id}))
		list.Children = append(list.Children, v.Row("row"+key, row))
	}
	list.Children = append(list.Children, ui.Box("h-10 flex-row gap-3 items-center",
		button("prev", "Previous", light, message{Kind: "page", ID: -pageSize}), button("next", "Next", light, message{Kind: "page", ID: pageSize}), ui.Text(status, note)))
	d := m.Editor.Model
	panel := ui.Box("flex-1 border border-zinc-200 rounded-xl p-5 gap-4", ui.Text(fmt.Sprintf("Project %04d", m.Editor.Props), heading), ui.Text("Project name", note),
		input(2, "title", d.Title))
	controls := ui.Box("flex-row gap-3 h-10")
	if d.State == "Unknown" {
		controls.Children = append(controls.Children, button("check", "Check status", dark, m.edit(edit{Kind: "check"})), button("retry", "Retry", light, m.edit(edit{Kind: "retry"})))
	} else if !d.busy() {
		controls.Children = append(controls.Children, button("save", "Save", dark, m.edit(edit{Kind: "save"})))
	}
	panel.Children = append(panel.Children, controls, ui.Text(d.State, note), ui.Text("Select rows with + and undo your last selection.", note))
	if m.ShowSettings {
		title := "Compact"
		if m.Compact {
			title = "Comfortable"
		}
		panel.Children = append(panel.Children, ui.Text("Settings", heading), button("density", title, light, message{Kind: "compact"}), ui.Text("Local time  "+m.Status, note))
	}
	return ui.Box("bg-white p-8 gap-5", ui.Box("flex-row h-12 items-center justify-between", ui.Text("Projects", "text-2xl font-semibold text-zinc-950"), button("settings", "Settings", light, message{Kind: "settings"})),
		ui.Box("flex-1 flex-row gap-5", list, panel))
}
