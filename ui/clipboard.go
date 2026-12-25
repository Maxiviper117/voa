package ui

import (
	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/internal/scene"
)

// ClipboardRequest is an explicit copy, cut or paste intent. OS adapters must
// execute it on the native owner and return a correlated ControlInput result.
type ClipboardRequest = scene.ClipboardRequest

type pendingClipboard struct {
	id         uint64
	target     *Control
	snapshot   editorSnapshot
	cut, paste bool
}

// TakeClipboardRequest drains the current input turn's one-shot OS intent.
// No native I/O is performed by the focus scope or its pure text controller.
func (f *FocusScope) TakeClipboardRequest() ClipboardRequest {
	r := f.clipboardRequest
	f.clipboardRequest = ClipboardRequest{}
	return r
}
func (f *FocusScope) cancelClipboard() {
	f.clipboardRequest = ClipboardRequest{}
	f.clipboardPending = pendingClipboard{}
}
func (f *FocusScope) clipboardShortcut(e ControlInput) bool {
	c := f.Focused
	if !e.Ctrl || c == nil || c.editor == nil || c.state.Disabled {
		return false
	}
	key := e.Key
	if key >= 'A' && key <= 'Z' {
		key += 'a' - 'A'
	}
	if key != 'c' && key != 'x' && key != 'v' {
		return false
	}
	if e.Repeat {
		return true
	}
	f.cancelClipboard()
	reason := map[int]string{'c': "copy", 'x': "cut", 'v': "paste"}[key]
	if !behavior.Dispatch(behavior.WithSource(behavior.SourceKeyboard, reason), c.beforeAction, nil) {
		return true
	}
	snap := c.editor.snapshot()
	write := key != 'v'
	text := ""
	if write {
		text = snap.selection.Selected(snap.value)
		if text == "" {
			return true
		}
	}
	if len(text) > scene.MaxClipboardBytes {
		return true
	}
	f.clipboardID++
	if f.clipboardID == 0 {
		panic("clipboard request ID exhausted")
	}
	f.clipboardPending = pendingClipboard{id: f.clipboardID, target: c, snapshot: snap, cut: key == 'x', paste: key == 'v'}
	f.clipboardRequest = ClipboardRequest{ID: f.clipboardID, Write: write, Text: text}
	return true
}
func (f *FocusScope) clipboardResult(e ControlInput) bool {
	p := f.clipboardPending
	if p.id == 0 || p.id != e.ClipboardID {
		return false
	}
	f.cancelClipboard()
	c := f.Focused
	if !e.ClipboardOK || c == nil || c != p.target || c.state.Disabled || c.editor == nil || c.editor.snapshot() != p.snapshot {
		return false
	}
	if p.cut {
		return c.editor.replace("", false)
	}
	if p.paste && e.Text != "" && len(e.Text) <= scene.MaxClipboardBytes {
		return c.editor.replace(e.Text, true)
	}
	return false
}
