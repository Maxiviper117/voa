package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"testing"
)

func TestIMECompositionTransaction(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("aé中z")
	editor := TextInput(s, "Editor", v, ControlOptions{AllowIMESurrounding: true})
	other := TextInput(s, "Other", s.State("other"), ControlOptions{})
	f := NewFocusScope(Box("", editor.Root, other.Root), editor, other)
	f.Focus(editor, true)
	gen := editor.Root.IMEGeneration
	send := func(g, id uint64, u scene.IMEUpdate) bool {
		return f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: id, IMEUpdate: u})
	}
	if !send(gen, 1, scene.IMEUpdate{Preedit: scene.IMEPreedit{Text: "に", CursorBegin: 3, CursorEnd: 3}}) {
		t.Fatal("preedit not admitted")
	}
	if v.Peek() != "aé中z" || editor.Semantics().Value != "aé中z" || editor.Root.TextPresentation().Text != "aé中zに" {
		t.Fatal("preedit leaked", v.Peek(), editor.Root.TextPresentation())
	}
	if !send(gen, 2, scene.IMEUpdate{Commit: "日本", DeleteBefore: 1, Preedit: scene.IMEPreedit{Text: "語", CursorBegin: 3, CursorEnd: 3}}) {
		t.Fatal("batch not admitted")
	}
	if v.Peek() != "aé中日本" || editor.Root.TextPresentation().Text != "aé中日本語" || editor.Root.IMEGeneration != gen {
		t.Fatal(v.Peek(), editor.Root.TextPresentation(), editor.Root.IMEGeneration, gen)
	}
	if send(gen, 2, scene.IMEUpdate{Commit: "duplicate"}) {
		t.Fatal("duplicate accepted")
	}
	if !send(gen, 3, scene.IMEUpdate{}) || editor.Root.IMEPreedit != nil {
		t.Fatal("preedit not cleared")
	}
	f.Focus(other, true)
	if send(gen, 4, scene.IMEUpdate{Commit: "stale"}) || v.Peek() != "aé中日本" || other.Semantics().Value != "other" {
		t.Fatal("stale editor modified")
	}
	f.Focus(editor, true)
	gen = editor.Root.IMEGeneration
	// Rejected byte boundary must be atomic and retire the current context.
	if !send(gen, 5, scene.IMEUpdate{Commit: "z", DeleteBefore: 1}) || v.Peek() != "aé中日本" || editor.Root.IMEGeneration == gen {
		t.Fatal("invalid deletion did not retire safely")
	}
}
func TestIMECompositionPrivacyAndVeto(t *testing.T) {
	s := NewRuntime().Scope()
	defer s.Dispose()
	v := s.State("secret")
	editor := TextInput(s, "Editor", v, ControlOptions{})
	f := NewFocusScope(Box("", editor.Root), editor)
	f.Focus(editor, true)
	g := editor.Root.IMEGeneration
	f.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: 1, IMEUpdate: scene.IMEUpdate{DeleteBefore: 1, Commit: "x"}})
	if v.Peek() != "secret" || editor.Root.IMEGeneration == g || editor.Root.BuildIMESurrounding() != nil {
		t.Fatal("private deletion accepted")
	}
	w := s.State("unchanged")
	veto := TextInput(s, "Veto", w, ControlOptions{BeforeAction: func(d *behavior.ChangeDetails) { d.Cancel() }})
	ff := NewFocusScope(Box("", veto.Root), veto)
	ff.Focus(veto, true)
	g = veto.Root.IMEGeneration
	ff.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: 1, IMEUpdate: scene.IMEUpdate{Preedit: scene.IMEPreedit{Text: "仮", CursorBegin: 3, CursorEnd: 3}}})
	ff.Handle(ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: g, IMESerial: 2, IMEUpdate: scene.IMEUpdate{Commit: "拒否", Preedit: scene.IMEPreedit{Text: "後", CursorBegin: 3, CursorEnd: 3}}})
	if w.Peek() != "unchanged" || veto.Root.IMEGeneration == g || veto.Root.IMEPreedit != nil {
		t.Fatal("veto leaked composition or changed model")
	}
}
