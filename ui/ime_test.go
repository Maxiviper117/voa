package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
	"testing"
)

func TestIMEEditorGeneration(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	a, b := s.State("old"), s.State("other")
	disabled := s.State(false)
	x, y := TextInput(s, "One", a, ControlOptions{Disabled: disabled}), TextInput(s, "Two", b, ControlOptions{})
	f := NewFocusScope(Box("", x.Root, y.Root), x, y)
	f.Focus(x, true)
	f.Handle(ControlInput{Kind: 5, Ctrl: true, Key: 'a'})
	id, session := x.Root.IMEGeneration, x.Root.IMESession
	commit := func(g, serial uint64, text string) bool {
		return f.Handle(ControlInput{Kind: scene.IMECommitKind, IMEGeneration: g, IMESerial: serial, Text: text})
	}
	if id == 0 || session == 0 || !commit(id, 1, "日本語 😀") || a.Peek() != "日本語 😀" {
		t.Fatal(a.Peek(), id)
	}
	if x.Root.IMEGeneration != id || x.Root.IMESession != session {
		t.Fatal("exact commit unnecessarily reset input context")
	}
	if commit(id, 1, "duplicate") || !commit(id, 2, "ação") || a.Peek() != "日本語 😀ação" {
		t.Fatal(a.Peek())
	}
	f.Handle(ControlInput{Kind: 5, Key: 1073741904})
	if x.Root.IMEGeneration == id || x.Root.IMESession != session || commit(id, 3, "stale selection") {
		t.Fatal("caret change didn't invalidate composition")
	}
	id = x.Root.IMEGeneration
	f.Focus(y, true)
	f.Focus(x, true)
	if x.Root.IMESession == session || commit(id, 4, "wrong target") {
		t.Fatal("focus ABA")
	}
	id = x.Root.IMEGeneration
	a.Set("external")
	if commit(id, 5, "stale model") || a.Peek() != "external" {
		t.Fatal("external model edit accepted")
	}
	id = x.Root.IMEGeneration
	if commit(id, 6, strings.Repeat("x", 257)) || commit(id, 7, "\xff") || commit(id, 8, "\x00") {
		t.Fatal("invalid atomic result")
	}
	disabled.Set(true)
	if commit(id, 9, "disabled") {
		t.Fatal("disabled editor accepted")
	}
	if x.Root.IMEGeneration != 0 || x.Root.IMESession != 0 {
		t.Fatal("disabled context retained")
	}
}
func TestIMEActionPolicy(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	val := s.State("unchanged")
	c := TextInput(s, "Editor", val, ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { d.Cancel() }})
	f := NewFocusScope(Box("", c.Root), c)
	f.Focus(c, true)
	if f.Handle(ControlInput{Kind: scene.IMECommitKind, IMEGeneration: c.Root.IMEGeneration, IMESerial: 1, Text: "拒否"}) || val.Peek() != "unchanged" {
		t.Fatal("rejected action committed")
	}
}
