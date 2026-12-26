package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/textdoc"
	"sync/atomic"
	"unicode/utf8"
)

var imeGeneration atomic.Uint64

type imeTarget struct {
	control                                   *Control
	snapshot                                  editorSnapshot
	generation, session, lastSerial, revision uint64
	expected                                  *editorSnapshot
}

func (f *FocusScope) clearIME() {
	if f.ime.control != nil {
		f.ime.control.Root.IMEGeneration = 0
		f.ime.control.Root.IMESession = 0
		f.ime.control.Root.IMERevision = 0
		f.ime.control.Root.IMEAcceptedSerial = 0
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
	f.ime = imeTarget{control: c, snapshot: snap, session: session, generation: id, revision: 1}
	c.Root.IMESession = session
	c.Root.IMEGeneration = id
	c.Root.IMERevision = 1
	return true
}

func (p *imeTarget) advance(serial uint64) {
	p.revision++
	if p.revision == 0 {
		panic("IME revision exhausted")
	}
	p.control.Root.IMERevision = p.revision
	p.control.Root.IMEAcceptedSerial = serial
	p.control.revision++
}

// Only a complete, correlated result may change the application's value. No preedit is
// projected into its model, history or application callbacks.
func (f *FocusScope) commitIME(e ControlInput) bool {
	f.SyncIME()
	p := &f.ime
	c := p.control
	if c == nil || e.IMEGeneration != p.generation || e.IMESerial == 0 || e.IMESerial <= p.lastSerial {
		return false
	}
	p.lastSerial = e.IMESerial
	// Legacy commit events cannot address a portable marked range.
	if pre := c.Root.IMEPreedit; pre != nil && pre.Anchored {
		return false
	}
	if e.Text == "" || len(e.Text) > scene.MaxClipboardBytes {
		return false
	}
	before, revision := p.snapshot, p.revision
	f.cancelClipboard()
	if !behavior.Dispatch(behavior.WithSource(behavior.SourceKeyboard, "ime-commit"), c.beforeAction, nil) {
		return false
	}
	if f.Focused != c || c.state.Disabled || c.editor.snapshot() != before || p.snapshot != before || p.generation != e.IMEGeneration || p.revision != revision {
		return false
	}
	// Keep the context alive across sequential exact IME commits (including
	// Latin keys returned by XIM). An external edit, navigation or reducer
	// transformation still retires it. The controlled projection is checked
	// before the next event can be dispatched.
	selection := before.selection
	next, ok := selection.Replace(before.value, e.Text, 256, false)
	if !ok {
		return false
	}
	if !c.editor.replace(e.Text, false) {
		return false
	}
	if f.Focused != c || p.generation != e.IMEGeneration {
		return true
	}
	p.expected = &editorSnapshot{value: next, selection: selection}
	p.advance(e.IMESerial)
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
	u := e.IMEUpdate
	p.lastSerial = e.IMESerial
	revision := p.revision
	// A stale same-generation range transaction is ignored, not allowed to
	// clear or overwrite the newer composing range.
	if u.ContextRevision != 0 && u.ContextRevision != p.revision {
		return false
	}
	retire := func() bool {
		f.SyncIME()
		if f.ime.control == c && f.ime.generation == e.IMEGeneration && f.ime.revision == revision {
			f.clearIME()
			f.SyncIME()
			c.revision++
		}
		return true
	}
	if !u.Valid() {
		return retire()
	}
	before := p.snapshot
	after := before
	oldPreedit := c.Root.IMEPreedit
	anchored := oldPreedit != nil && oldPreedit.Anchored
	// The legacy backend has no revisioned marked-range protocol.
	if anchored && u.ContextRevision == 0 {
		return false
	}
	context := func(s editorSnapshot) *scene.IMESurrounding {
		if !c.Root.AllowIMESurrounding {
			return nil
		}
		return scene.BuildIMESurrounding(s.value, s.selection.Caret, s.selection.Anchor)
	}
	relative := u.RelativeDelete.Unit != scene.IMEDeleteNone
	if relative {
		// Only the blind/native-limited lane may use this operation. A private
		// unanchored preedit visually replaces the latent selection; protecting
		// the selection therefore protects the entire composing interval.
		ctx := context(before)
		if (ctx != nil && !ctx.Cropped) || anchored || !utf8.ValidString(before.value) {
			return retire()
		}
		runes := []rune(before.value)
		lo, hi := before.selection.Range()
		if lo < 0 || hi > len(runes) {
			return retire()
		}
		a, b := len(string(runes[:lo])), len(string(runes[:hi]))
		left, right, ok := textdoc.SurroundingDeleteBounds(before.value, a, b, int(u.RelativeDelete.Before), int(u.RelativeDelete.After), u.RelativeDelete.Unit == scene.IMEDeleteScalars)
		if !ok {
			return retire()
		}
		u.DeleteBefore, u.DeleteAfter = uint32(a-left), uint32(right-b)
	} else if u.DeleteBefore != 0 || u.DeleteAfter != 0 {
		ctx := context(before)
		if ctx == nil || uint64(u.DeleteBefore) > uint64(min(ctx.Cursor, ctx.Anchor)) || uint64(u.DeleteAfter) > uint64(len(ctx.Text)-max(ctx.Cursor, ctx.Anchor)) {
			return retire()
		}
	}
	// An explicit disjoint range takes precedence over latent selection or
	// the previously marked range; never union them. A commit with no
	// explicit range replaces the current marked range.
	if u.Replace.Present {
		ctx := context(before)
		if ctx == nil {
			return retire()
		}
		a, b, ok := ctx.ResolveOffsets(before.value, before.selection.Caret, before.selection.Anchor, u.Replace.Start, u.Replace.End)
		if !ok {
			return retire()
		}
		after.selection.Caret, after.selection.Anchor = b, a
	} else if anchored && u.HasCommit() {
		if !c.Root.AllowIMESurrounding || !oldPreedit.ValidForLabel(before.value) || u.DeleteBefore != 0 || u.DeleteAfter != 0 {
			return retire()
		}
		after.selection.Caret, after.selection.Anchor = oldPreedit.AnchorEnd, oldPreedit.AnchorStart
	}
	edit := u.HasCommit() || u.DeleteBefore != 0 || u.DeleteAfter != 0
	if edit {
		limit := 256
		if relative {
			limit = max(limit, utf8.RuneCountInString(before.value))
		} // allow shrinking an over-limit externally supplied document
		next, ok := after.selection.ApplyIMEWithOptions(before.value, u.Commit, u.DeleteBefore, u.DeleteAfter, limit, behavior.IMEOptions{CommitPresent: u.CommitPresent, Caret: u.CommitCaret})
		if !ok {
			return retire()
		}
		after.value = next
	}
	// Both result-context ranges are validated against the same candidate
	// (before explicit selection changes its context window). An invalid
	// successor range must reject the commit too, never a partial edit.
	pre := u.Preedit
	if relative && oldPreedit != nil {
		pre = *oldPreedit
	}
	if pre.Text == "" {
		pre = scene.IMEPreedit{}
	}
	if u.Mark.Present || u.Selection.Present {
		ctx := context(after)
		if ctx == nil || (u.VisualSelection.Present && ctx.Cropped) {
			return retire()
		}
		if u.Mark.Present {
			a, b, ok := ctx.ResolveOffsets(after.value, after.selection.Caret, after.selection.Anchor, u.Mark.Start, u.Mark.End)
			if !ok {
				return retire()
			}
			if a != b || pre.Text != "" || u.ExplicitEmptyPreedit {
				pre.Anchored, pre.MarkOnly = true, pre.Text == "" && !u.ExplicitEmptyPreedit
				pre.EmptyComposition = u.ExplicitEmptyPreedit
				pre.VisualSelection = u.VisualSelection
				pre.AnchorStart, pre.AnchorEnd = a, b
			}
		}
		if u.Selection.Present {
			a, b, ok := ctx.ResolveOffsets(after.value, after.selection.Caret, after.selection.Anchor, u.Selection.Cursor, u.Selection.Anchor)
			if !ok {
				return retire()
			}
			after.selection.Caret, after.selection.Anchor = a, b
			if !edit && after.selection != before.selection {
				after.selection.Revision++
			}
		}
	}
	// Selection-only requests preserve a marked region unless the native
	// batch supplies another composing projection. Explicit mark-only and
	// commit-with-next-preedit all share the same atomic validation.
	if anchored && u.Selection.Present && !edit && !u.Mark.Present && u.Preedit.Text == "" {
		pre = *oldPreedit
	}
	if !pre.ValidForLabel(after.value) {
		return retire()
	}
	edit = edit || after.selection != before.selection
	if edit {
		f.cancelClipboard()
		if !behavior.Dispatch(behavior.WithSource(behavior.SourceKeyboard, "ime-update"), c.beforeAction, nil) {
			return retire()
		}
		if p.generation == e.IMEGeneration && p.revision != revision {
			return false
		}
		if f.Focused != c || c.state.Disabled || c.editor.snapshot() != before || p.generation != e.IMEGeneration || p.snapshot != before || c.editor.applyIME == nil {
			return retire()
		}
		if !c.editor.applyIME(before, after) {
			return retire()
		}
		if f.Focused != c || p.generation != e.IMEGeneration {
			return true
		}
		p.expected = &after
	}
	visible := pre.Text != "" || pre.MarkOnly || pre.EmptyComposition
	changed := (oldPreedit == nil && visible) || (oldPreedit != nil && (!visible || *oldPreedit != pre))
	if changed {
		if visible {
			c.Root.IMEPreedit = &pre
		} else {
			c.Root.IMEPreedit = nil
		}
	}
	// A revisioned no-op still acknowledges the transaction; a normal
	// Wayland empty batch need not republish an identical scene.
	if changed || edit || u.ContextRevision != 0 {
		p.advance(e.IMESerial)
	}
	if edit && p.expected != nil && c.editor.snapshot().value == p.expected.value {
		f.SyncIME()
	}
	return changed || edit || u.ContextRevision != 0
}
