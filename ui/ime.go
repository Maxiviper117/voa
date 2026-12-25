package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"sync/atomic"
)

var imeGeneration atomic.Uint64

type imeTarget struct {
	control                         *Control
	snapshot                        editorSnapshot
	generation, session, lastSerial uint64
	expected                        *editorSnapshot
}

func (f *FocusScope) clearIME() {
	if f.ime.control != nil {
		f.ime.control.Root.IMEGeneration = 0
		f.ime.control.Root.IMESession = 0
		f.ime.control.Root.IMEPreedit = nil
	}
	f.ime = imeTarget{}
}

// SyncIME captures the active editor after focus and model projection.
// A caret change, selection change, disable or remount retires the exact
// old generation, even if focus or text eventually returns to the same value.
func (f *FocusScope) SyncIME() bool {
	c := f.Focused
	root, _ := f.active()
	if c == nil || c.editor == nil || c.state.Disabled || !contains(root, c.Root) {
		changed := f.ime.generation != 0
		f.clearIME()
		return changed
	}
	snap := c.editor.snapshot()
	session := uint64(0)
	if f.ime.control == c {
		session = f.ime.session
		if expected := f.ime.expected; expected != nil {
			f.ime.expected = nil
			if snap.value == expected.value && snap.selection.Caret == expected.selection.Caret && snap.selection.Anchor == expected.selection.Anchor {
				f.ime.snapshot = snap
				return false
			}
			// A reducer rejected or transformed the native edit; retire its context.
		} else if f.ime.snapshot == snap {
			return false
		}
	}
	f.clearIME()
	id := imeGeneration.Add(1)
	if id == 0 {
		panic("IME generation exhausted")
	}
	if session == 0 {
		session = id
	}
	f.ime = imeTarget{control: c, snapshot: snap, session: session, generation: id}
	c.Root.IMESession = session
	c.Root.IMEGeneration = id
	return true
}

// The composing text is drawn by the OS input method; only a complete,
// correlated result may change the application's value. No preedit is
// projected into its model, history or application callbacks.
func (f *FocusScope) commitIME(e ControlInput) bool {
	f.SyncIME()
	p := &f.ime
	c := p.control
	if c == nil || e.IMEGeneration != p.generation || e.IMESerial == 0 || e.IMESerial <= p.lastSerial {
		return false
	}
	p.lastSerial = e.IMESerial
	if e.Text == "" || len(e.Text) > scene.MaxClipboardBytes {
		return false
	}
	f.cancelClipboard()
	if !behavior.Dispatch(behavior.WithSource(behavior.SourceKeyboard, "ime-commit"), c.beforeAction, nil) {
		return false
	}
	if f.Focused != c || c.state.Disabled || c.editor.snapshot() != p.snapshot || p.generation != e.IMEGeneration {
		return false
	}
	// Keep the context alive across sequential exact IME commits (including
	// Latin keys returned by XIM). An external edit, navigation or reducer
	// transformation still retires it. The controlled projection is checked
	// before the next event can be dispatched.
	selection := p.snapshot.selection
	next, ok := selection.Replace(p.snapshot.value, e.Text, 256, false)
	if !ok {
		return false
	}
	if !c.editor.replace(e.Text, false) {
		return false
	}
	p.expected = &editorSnapshot{value: next, selection: selection}
	if c.Root.IMEPreedit != nil {
		c.Root.IMEPreedit = nil
		c.revision++
	}
	if c.editor.snapshot().value == next {
		f.SyncIME()
	}
	return true
}

// applyIMEUpdate atomically admits one native batch. Preedit is only a render
// projection; model edits pass through the same before-action and controlled
// value path as ordinary typing.
func (f *FocusScope) applyIMEUpdate(e ControlInput) bool {
	f.SyncIME()
	p := &f.ime
	c := p.control
	if c == nil || e.IMEGeneration != p.generation || e.IMESerial == 0 || e.IMESerial <= p.lastSerial {
		return false
	}
	p.lastSerial = e.IMESerial
	u := e.IMEUpdate
	retire := func() bool {
		f.SyncIME()
		if f.ime.control == c && f.ime.generation == e.IMEGeneration {
			f.clearIME()
			f.SyncIME()
			c.revision++
		}
		return true
	}
	if !u.Valid() {
		return retire()
	}
	if u.Preedit.Text == "" {
		u.Preedit = scene.IMEPreedit{}
	}
	if u.DeleteBefore != 0 || u.DeleteAfter != 0 {
		context := c.Root.BuildIMESurrounding()
		if context == nil || uint64(u.DeleteBefore) > uint64(min(context.Cursor, context.Anchor)) || uint64(u.DeleteAfter) > uint64(len(context.Text)-max(context.Cursor, context.Anchor)) {
			return retire()
		}
	}
	edit := u.HasCommit() || u.DeleteBefore != 0 || u.DeleteAfter != 0
	if edit {
		candidate := p.snapshot.selection
		next, ok := candidate.ApplyIMEWithOptions(p.snapshot.value, u.Commit, u.DeleteBefore, u.DeleteAfter, 256, behavior.IMEOptions{CommitPresent: u.CommitPresent, Caret: u.CommitCaret})
		if !ok {
			return retire()
		}
		f.cancelClipboard()
		if !behavior.Dispatch(behavior.WithSource(behavior.SourceKeyboard, "ime-update"), c.beforeAction, nil) {
			return retire()
		}
		if f.Focused != c || c.state.Disabled || c.editor.snapshot() != p.snapshot || p.generation != e.IMEGeneration || c.editor.applyIME == nil {
			return retire()
		}
		if !c.editor.applyIME(u) {
			return retire()
		}
		if f.Focused != c || p.generation != e.IMEGeneration {
			return true
		}
		p.expected = &editorSnapshot{value: next, selection: candidate}
	}
	oldPreedit := c.Root.IMEPreedit
	changed := (oldPreedit == nil && u.Preedit.Text != "") || (oldPreedit != nil && (u.Preedit.Text == "" || *oldPreedit != u.Preedit))
	if changed {
		if u.Preedit.Text == "" {
			c.Root.IMEPreedit = nil
		} else {
			pre := u.Preedit
			c.Root.IMEPreedit = &pre
		}
		c.revision++
	}
	if edit && p.expected != nil && c.editor.snapshot().value == p.expected.value {
		f.SyncIME()
	}
	return changed || edit
}
