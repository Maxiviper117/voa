package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
	"testing"
)

func TestClipboardEditorIntent(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	a, b := s.State("ação 😀"), s.State("other")
	x, y := TextInput(s, "One", a, ControlOptions{}), TextInput(s, "Two", b, ControlOptions{})
	f := NewFocusScope(Box("", x.Root, y.Root), x, y)
	f.Focus(x, true)
	key := func(k int) ClipboardRequest {
		t.Helper()
		f.Handle(ControlInput{Kind: 5, Ctrl: true, Key: k})
		return f.TakeClipboardRequest()
	}
	result := func(r ClipboardRequest, ok bool, v string) bool {
		return f.Handle(ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: r.ID, ClipboardOK: ok, Text: v})
	}
	if r := key('c'); r.ID != 0 {
		t.Fatal("copy with no selection")
	}
	key('a')
	if x.Root.SelectionStart != 0 || x.Root.SelectionEnd != 6 {
		t.Fatal("missing visual selection", x.Root.SelectionEnd)
	}
	copy := key('c')
	if !copy.Write || copy.Text != "ação 😀" || copy.ID == 0 {
		t.Fatal(copy)
	}
	result(copy, true, "")
	if a.Peek() != "ação 😀" {
		t.Fatal("copy modified editor")
	}
	cut := key('x')
	if a.Peek() != "ação 😀" {
		t.Fatal("cut before owner acknowledgement")
	}
	if result(cut, false, "") || a.Peek() != "ação 😀" {
		t.Fatal("failed cut modified editor")
	}
	cut = key('x')
	if !result(cut, true, "") || a.Peek() != "" {
		t.Fatal("cut didn't apply exactly once")
	}
	if result(cut, true, "") {
		t.Fatal("duplicate cut")
	}
	paste := key('v')
	if paste.Write || paste.ID == 0 {
		t.Fatal(paste)
	}
	if !result(paste, true, "Olá\r\n世界 😀") || a.Peek() != "Olá 世界 😀" {
		t.Fatal(a.Peek())
	}
	if result(paste, true, "duplicate") {
		t.Fatal("duplicate paste")
	}
	stale := key('v')
	f.Focus(y, true)
	f.Focus(x, true)
	if result(stale, true, "wrong") || a.Peek() != "Olá 世界 😀" || b.Peek() != "other" {
		t.Fatal("focus ABA accepted stale paste")
	}
	stale = key('v')
	a.Set("external")
	if result(stale, true, "wrong") || a.Peek() != "external" {
		t.Fatal("stale model paste")
	}
	stale = key('v')
	f.Handle(ControlInput{Kind: 5, Key: 1073741904})
	if result(stale, true, "wrong") {
		t.Fatal("stale caret paste")
	}
	paste = key('v')
	if result(paste, true, strings.Repeat("x", 257)) || a.Peek() != "external" {
		t.Fatal("oversize pasted")
	}
	stale = key('v')
	paste = key('v')
	if result(stale, true, "old") || !result(paste, true, "new") {
		t.Fatal("superseded paste")
	}
}
func TestClipboardActionCancellation(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("private")
	c := TextInput(s, "secret", v, ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { d.Cancel() }})
	f := NewFocusScope(Box("", c.Root), c)
	f.Focus(c, true)
	f.Handle(ControlInput{Kind: 5, Ctrl: true, Key: 'a'})
	f.Handle(ControlInput{Kind: 5, Ctrl: true, Key: 'c'})
	if r := f.TakeClipboardRequest(); r.ID != 0 {
		t.Fatal("canceled action read/wrote clipboard")
	}
}
