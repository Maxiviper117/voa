package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Maxiviper117/voa/app"
)

const pageSize = 10

type model struct {
	Tree                           app.Tree
	List, Settings                 app.Mount
	Editor                         app.Child[int, editor]
	Titles                         map[int]string
	Selected                       map[int]bool
	Undo                           []int
	Results                        []int
	Query, Filter, Status          string
	Offset, Focus                  int
	Token, Sequence                uint64
	Session                        string
	Pending, ShowSettings, Compact bool
}

type message struct {
	Kind, Text, Operation string
	ID                    int
	Rows                  []int
	Edit                  app.Addressed[edit]
}

type step = app.Step[model, message, app.None]

func next(m model) step { return app.Next[model, message, app.None](m) }
func clone(m model) model {
	m.Titles = maps.Clone(m.Titles)
	m.Results = slices.Clone(m.Results)
	m.Selected = maps.Clone(m.Selected)
	m.Undo = slices.Clone(m.Undo)
	return m
}

func initial(session string, titles map[int]string) model {
	m := model{Session: session, Titles: titles, Selected: map[int]bool{}}
	m.Tree, m.List = m.Tree.Mount(app.Root(), "projects")
	m.Results = search(titles, "")
	m.open(1)
	return m
}
func (m *model) focus(id int) { m.Focus = id; m.Token++ }
func (m *model) open(id int) {
	if m.Editor.ID != app.Root() {
		m.Tree = m.Tree.Dispose(m.Editor.ID)
	}
	m.Tree, m.Editor.ID = m.Tree.Mount(m.List, fmt.Sprint(id))
	m.Editor.Props = id
	m.Editor.Model = editor{Title: m.Titles[id]}
	m.focus(0)
}
func search(titles map[int]string, q string) []int {
	var ids []int
	for id, title := range titles {
		if strings.Contains(strings.ToLower(title), strings.ToLower(q)) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
func (m model) visible() []int {
	if m.Filter == "" {
		return m.Results
	}
	var rows []int
	for _, id := range m.Results {
		if m.Selected[id] {
			rows = append(rows, id)
		}
	}
	return rows
}
func (m model) find() step {
	m.Pending = true
	return next(m).Issue(app.Command{Owner: m.List, Kind: "search", Key: "search", Payload: m.Query, Policy: app.Latest})
}
func update(m model, e message) step {
	switch e.Kind {
	case "focus":
		m.focus(e.ID)
	case "query":
		m.Query = e.Text
		return m.find()
	case "searchFailed":
		m.Pending = false
	case "results":
		m.Results = e.Rows
		m.Pending = false
		m.Offset = 0
	case "select", "undo":
		id := e.ID
		if e.Kind == "undo" {
			if len(m.Undo) == 0 {
				return next(m)
			}
			id = m.Undo[len(m.Undo)-1]
			m.Undo = m.Undo[:len(m.Undo)-1]
		} else {
			if _, ok := m.Titles[id]; !ok {
				return next(m)
			}
			m.Undo = append(m.Undo, id)
			if len(m.Undo) > 32 {
				m.Undo = m.Undo[1:]
			}
		}
		if m.Selected[id] {
			delete(m.Selected, id)
		} else {
			m.Selected[id] = true
		}
		m.Offset = min(m.Offset, max(0, len(m.visible())-pageSize))
	case "filter":
		if m.Filter == "" {
			m.Filter = "selected"
		} else {
			m.Filter = ""
		}
		m.Offset = 0
	case "page":
		m.Offset = max(0, min(m.Offset+e.ID, max(0, len(m.visible())-pageSize)))
	case "open":
		if _, ok := m.Titles[e.ID]; ok && !m.Editor.Model.busy() {
			m.open(e.ID)
		}
	case "settings":
		m.ShowSettings = !m.ShowSettings
		m.focus(0)
		if m.ShowSettings {
			m.Tree, m.Settings = m.Tree.Mount(app.Root(), "settings")
		} else {
			m.Tree = m.Tree.Dispose(m.Settings)
		}
	case "compact":
		m.Compact = !m.Compact
	case "clock":
		if m.ShowSettings {
			m.Status = e.Text
		}
	case "edit":
		if e.Edit.Message.Kind == "save" {
			m.Sequence++
			e.Edit.Message.Operation = fmt.Sprintf("%s-%d", m.Session, m.Sequence)
		}
		old := m.Editor.Model
		if kind := e.Edit.Message.Kind; kind == "insert" || kind == "delete" {
			e.Edit.Message = edit{Kind: "change", Text: change(old.Title, e.Edit.Message.Text, kind == "delete")}
		}
		result, ok := app.Route(m.Tree, m.List, m.Editor, e.Edit, detail)
		if !ok {
			return next(m)
		}
		m.Editor.Model = result.Model()
		if e.Edit.Message.Kind == "change" && old.State == m.Editor.Model.State && old.Title != m.Editor.Model.Title {
			return next(m).PatchLabel("title")
		}
		return app.Lift(next(m), result, func(f saved) message { return message{Kind: "committed", ID: f.ID, Text: f.Title} })
	case "committed":
		m.Titles[e.ID] = e.Text
		return m.find()
	}
	return next(m)
}

func (m model) edit(e edit) message {
	return message{Kind: "edit", Edit: app.Addressed[edit]{Parent: m.List, Child: m.Editor.ID, Message: e}}
}

type editor struct{ Title, State, Operation string }

func (e editor) busy() bool {
	return e.State == "Saving" || e.State == "Unknown" || e.State == "Checking"
}

type edit struct{ Kind, Text, Operation string }
type saved struct {
	ID    int
	Title string
}
type detailStep = app.Step[editor, edit, saved]

func detail(id int) app.Feature[editor, edit, saved] {
	return app.Reduce[editor, edit, saved](func(m editor, e edit) detailStep {
		current := func() detailStep { return app.Next[editor, edit, saved](m) }
		switch e.Kind {
		case "change":
			if !m.busy() {
				m.Title = e.Text
				m.State = ""
			}
		case "save", "retry", "check":
			if e.Kind == "save" {
				if m.busy() {
					return current()
				}
				if len([]rune(strings.TrimSpace(m.Title))) < 3 {
					m.State = "Enter at least three characters"
					return current()
				}
				m.Operation = e.Operation
			} else if m.State != "Unknown" {
				return current()
			}
			kind := "write"
			m.State = "Saving"
			if e.Kind == "check" {
				kind = "read"
				m.State = "Checking"
			}
			return current().Issue(app.Command{Kind: kind, Key: "persist", Payload: fmt.Sprintf("%d\n%s", id, m.Title), Operation: m.Operation, Policy: app.SingleFlight})
		case "unknown", "saved", "rejected":
			if e.Operation != m.Operation || (m.State != "Saving" && m.State != "Checking") {
				return current()
			}
			if e.Kind == "rejected" && m.State == "Saving" {
				m.State = "Request rejected. Try again."
			} else if e.Kind != "saved" {
				m.State = "Unknown"
			} else {
				m.State = "Saved"
				return current().Emit(saved{id, m.Title})
			}
		}
		return current()
	})
}
