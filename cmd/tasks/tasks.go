package main

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

const pageSize = 10

type task struct {
	title string
	done  bool
}
type board struct {
	rows                 []task
	offset, focus, caret int
	token                uint64
	open                 bool
}
type action uint8

const (
	focus action = iota
	toggle
	tab
	left
	right
	insert
	erase
	all
	openOnly
	prev
	next
)

type message struct {
	kind action
	id   int
	text string
}

func tasks(n int) app.Program[board, message] {
	m := board{rows: make([]task, n)}
	for i := range m.rows {
		m.rows[i] = task{organisms.TaskTitle(i + 1), (i+1)%5 == 0}
	}
	// Rows are immutable. The reducer copies the slice only before an edit.
	return app.Program[board, message]{Window: app.Window{Title: "Voa - Task workspace", Width: 1160, Height: 820}, Initial: m, Clone: func(m board) board { return m }, Feature: app.Reduce[board, message, app.None](update), Template: taskTemplate}
}
func (m board) visible() ([]int, int) {
	ids := make([]int, 0, pageSize)
	total := 0
	for i, r := range m.rows {
		if m.open && r.done {
			continue
		}
		if total >= m.offset && len(ids) < pageSize {
			ids = append(ids, i+1)
		}
		total++
	}
	return ids, total
}
func (m *board) setFocus(id int) {
	if id == m.focus {
		return
	}
	m.focus = id
	m.token++
	m.caret = 0
	if id != 0 {
		m.caret = utf8.RuneCountInString(m.rows[id-1].title)
	}
}
func update(m board, e message) app.Step[board, message, app.None] {
	ids, _ := m.visible()
	switch e.kind {
	case focus:
		if slices.Contains(ids, e.id) {
			m.setFocus(e.id)
		}
	case toggle:
		if slices.Contains(ids, e.id) {
			m.rows = slices.Clone(m.rows)
			m.rows[e.id-1].done = !m.rows[e.id-1].done
		}
	case all, openOnly:
		m.open = e.kind == openOnly
		m.offset = 0
	case prev:
		m.offset = max(0, m.offset-pageSize)
	case next:
		m.offset += pageSize
	case tab:
		if len(ids) > 0 {
			m.setFocus(ids[(slices.Index(ids, m.focus)+1)%len(ids)])
		}
	case left:
		m.caret = max(0, m.caret-1)
	case right, insert, erase:
		if m.focus == 0 {
			break
		}
		t := []rune(m.rows[m.focus-1].title)
		if e.kind == right {
			m.caret = min(len(t), m.caret+1)
			break
		}
		if e.kind == insert {
			r := []rune(e.text)
			t = slices.Insert(t, m.caret, r...)
			m.caret += len(r)
		} else if m.caret > 0 {
			t = slices.Delete(t, m.caret-1, m.caret)
			m.caret--
		}
		m.rows = slices.Clone(m.rows)
		m.rows[m.focus-1].title = string(t)
	}
	ids, total := m.visible()
	if m.offset >= total {
		m.offset = max(0, total-pageSize)
		ids, _ = m.visible()
	}
	if !slices.Contains(ids, m.focus) {
		m.setFocus(0)
	}
	return app.Next[board, message, app.None](m)
}

type visibleTask struct {
	id int
	task
}
type taskPage struct {
	rows                               [pageSize]visibleTask
	count, total, focus, offset, caret int
	token                              uint64
}

func taskTemplate(p *app.Projections[board]) func(*app.View[message]) *ui.Node {
	app.BindLabel(p, "editing", func(m board) string {
		if m.focus == 0 {
			return ""
		}
		return m.rows[m.focus-1].title
	})
	shape := app.Select(p, func(m board) taskPage {
		ids, total := m.visible()
		page := taskPage{count: len(ids), total: total, focus: m.focus, offset: m.offset, caret: m.caret, token: m.token}
		for i, id := range ids {
			r := m.rows[id-1]
			if id == m.focus && m.caret == utf8.RuneCountInString(r.title) {
				r.title = ""
				page.caret = -1
			}
			page.rows[i] = visibleTask{id, r}
		}
		return page
	})
	return func(v *app.View[message]) *ui.Node { return page(v, shape.Preview()) }
}
func page(v *app.View[message], m taskPage) *ui.Node {
	total := m.total
	list := ui.Box("gap-1")
	v.Navigation(message{kind: tab}, message{kind: left}, message{kind: right})
	v.Focus(ui.KeyRef{ID: m.focus, Epoch: m.token}, m.token, func(text string, back bool) message {
		if back {
			return message{kind: erase}
		}
		return message{kind: insert, text: text}
	})
	for _, r := range m.rows[:m.count] {
		id := r.id
		key := fmt.Sprintf("task-%d", id)
		mark, status, color := "[ ]", "Open", "text-slate-400"
		if r.done {
			mark, status, color = "[x]", "Done", "text-emerald-300"
		}
		cls := "flex-1 h-10 text-sm rounded-lg px-3 border border-slate-700 bg-slate-950"
		if m.focus == id {
			cls += " border-indigo-400"
		}
		editor := ui.Editor(r.title, cls, m.focus == id)
		v.Action(key+"/focus", editor, message{kind: focus, id: id})
		if m.focus == id {
			if m.caret < 0 {
				v.Key("editing", editor)
			} else {
				editor.Caret = m.caret
			}
		}
		row := ui.Box("h-12 flex-row items-center px-3 py-1 gap-3 rounded-lg bg-slate-900",
			v.Action(key+"/toggle", ui.Button(mark, "w-16 h-10 text-sm bg-slate-800 rounded-lg", nil), message{kind: toggle, id: id}),
			editor, ui.Text(status, "w-24 font-semibold text-sm "+color))
		list.Children = append(list.Children, v.Row(key, row))
	}
	label := fmt.Sprintf("%d-%d of %d tasks", min(total, m.offset+1), m.offset+m.count, total)
	return organisms.TaskLayout(list, ui.Text(label, "text-xs font-mono text-slate-400"), func(name, cls string) *ui.Node {
		kind := map[string]action{"All tasks": all, "Open only": openOnly, "Previous": prev, "Next": next}[name]
		return v.Action(name, ui.Button(name, cls, nil), message{kind: kind})
	})
}
