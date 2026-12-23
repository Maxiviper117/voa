package main

import (
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/app"
)

func TestLostAckAndIdempotentRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	s, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.dropReply = true
	m := initial("session", s.data.Titles)
	m = update(m, m.edit(edit{Kind: "change", Text: "Renamed"})).Model()
	save := update(m, m.edit(edit{Kind: "save"}))
	m = save.Model()
	first := app.Request{Command: save.Commands()[0], ID: 42, Parent: m.List}
	if m.Editor.Model.State != "Saving" {
		t.Fatal(m)
	}
	m = update(m, s.service(t.Context(), first)).Model()
	if m.Editor.Model.State != "Unknown" {
		t.Fatal(m.Editor)
	}
	retry := update(m, m.edit(edit{Kind: "retry"}))
	second := app.Request{Command: retry.Commands()[0], ID: 43, Parent: m.List}
	if first.Operation == "" || first.Operation != second.Operation {
		t.Fatal(second)
	}
	reopened, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	result := reopened.service(t.Context(), second)
	m = update(retry.Model(), result).Model()
	if m.Editor.Model.State != "Saved" || len(reopened.data.Operations) != 1 || reopened.data.Titles[1] != "Renamed" {
		t.Fatal("retry lost or duplicated persisted operation")
	}
	second.Command = app.WithInput(second.Command, persistProject{ID: 1, Title: "Conflicting"})
	if reopened.persist(second) {
		t.Fatal("accepted operation ID collision")
	}
	old := m.edit(edit{Kind: "change", Text: "stale"})
	m = update(m, message{Kind: "open", ID: 2}).Model()
	m = update(m, old).Model()
	if m.Editor.Model.Title == "stale" {
		t.Fatal("disposed editor changed sibling")
	}
}

func TestValidationAndSelection(t *testing.T) {
	s, _ := load(filepath.Join(t.TempDir(), "new"))
	m := initial("test", s.data.Titles)
	m = update(m, m.edit(edit{Kind: "change", Text: " "})).Model()
	save := update(m, m.edit(edit{Kind: "save"}))
	if len(save.Commands()) != 0 || save.Model().Editor.Model.State == "" {
		t.Fatal("invalid save")
	}
	for _, id := range []int{4, 55, 82} {
		m = update(m, message{Kind: "select", ID: id}).Model()
	}
	m = update(m, message{Kind: "undo"}).Model()
	m = update(m, message{Kind: "filter"}).Model()
	if rows := m.visible(); len(rows) != 2 || rows[0] != 4 || rows[1] != 55 {
		t.Fatal(rows)
	}
}
