package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
)

// editorClipboard exposes only immutable selection snapshots and validated edit
// callbacks to the focus scope. The clipboard itself belongs to the OS thread.
type editorClipboard struct {
	snapshot func() editorSnapshot
	replace  func(string, bool) bool
	applyIME func(scene.IMEUpdate) bool
}
type editorSnapshot struct {
	value     string
	selection behavior.EditorSelection
}

// TextInput binds a single-line editor to a string signal.
func TextInput(s *Scope, label string, value *Signal[string], opts ControlOptions) *Control {
	n := makeNode("input", "", "")
	n.AllowIMESurrounding = opts.AllowIMESurrounding
	c := &Control{Root: n, semantics: Semantics{Role: "textbox", Name: label}}
	var selection behavior.EditorSelection
	focused := false
	observed := value.Peek()
	observedDisabled := false
	render := func() {
		oldCaret, oldStart, oldEnd := n.Caret, n.SelectionStart, n.SelectionEnd
		if focused {
			n.Caret = selection.Caret
			n.SelectionStart, n.SelectionEnd = selection.Range()
		} else {
			n.Caret = -1
			n.SelectionStart, n.SelectionEnd = 0, 0
		}
		if oldCaret != n.Caret || oldStart != n.SelectionStart || oldEnd != n.SelectionEnd {
			c.revision++
		}
	}
	reconcile := func(v string) {
		if v != observed || c.state.Disabled != observedDisabled {
			observedDisabled = c.state.Disabled
			observed = v
			selection.Revision++
			selection.Clamp(v)
		}
	}
	c.focus = func(v bool) { focused = v; selection.Move(len([]rune(value.Peek())), false, value.Peek()); render() }
	c.activate = func(float64, float64) { selection.Move(selection.Caret, false, value.Peek()); render() }
	replace := func(text string, paste bool) bool {
		old := value.Peek()
		reconcile(old)
		next, ok := selection.Replace(old, text, 256, paste)
		if !ok {
			return false
		}
		value.Set(next)
		render()
		return true
	}
	c.text = func(v string) bool { return replace(v, false) }
	c.editor = &editorClipboard{snapshot: func() editorSnapshot { v := value.Peek(); reconcile(v); return editorSnapshot{v, selection} }, replace: replace, applyIME: func(u scene.IMEUpdate) bool {
		old := value.Peek()
		reconcile(old)
		candidate := selection
		next, ok := candidate.ApplyIMEWithOptions(old, u.Commit, u.DeleteBefore, u.DeleteAfter, 256, behavior.IMEOptions{CommitPresent: u.CommitPresent, Caret: u.CommitCaret})
		if !ok {
			return false
		}
		selection = candidate
		if next != old {
			value.Set(next)
		}
		render()
		return true
	}}
	c.key = func(e ControlInput) bool {
		old := value.Peek()
		reconcile(old)
		selection.Clamp(old)
		a, b := selection.Range()
		length := len([]rune(old))
		if e.Ctrl {
			if e.Key == 'a' || e.Key == 'A' {
				selection.Move(0, false, old)
				selection.Move(length, true, old)
				render()
				return true
			}
			return false
		}
		move := func(to int) { selection.Move(to, e.Shift, old); render() }
		switch e.Key {
		case 8:
			if a == b && a > 0 {
				selection.Move(a-1, true, old)
			}
			if a != b || a > 0 {
				return replace("", false)
			}
		case 127:
			if a == b && b < length {
				selection.Move(b+1, true, old)
			}
			if a != b || b < length {
				return replace("", false)
			}
		case 1073741904:
			if !e.Shift && a != b {
				move(a)
			} else {
				move(selection.Caret - 1)
			}
		case 1073741903:
			if !e.Shift && a != b {
				move(b)
			} else {
				move(selection.Caret + 1)
			}
		case 1073741898:
			move(0)
		case 1073741901:
			move(length)
		default:
			return false
		}
		return true
	}
	return attach(s, c, opts, map[string]slot{"root": {n, "h-9 px-3 text-sm", "bg-white border border-zinc-300 rounded-lg text-zinc-950 hover:border-zinc-400 focus-visible:ring-2 focus-visible:ring-blue-500 disabled:bg-zinc-100 disabled:text-zinc-400"}}, func(r Read) { v := value.Get(r); reconcile(v); n.Label = v; c.semantics.Value = v; render() })
}
