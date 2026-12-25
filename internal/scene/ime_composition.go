package scene

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// IMEUpdateKind is one complete native input-method transaction, including
// committed text, surrounding deletion, and an ephemeral new preedit.
const IMEUpdateKind = 15

// IMEPreedit describes a platform-provided composing string. Cursor offsets
// are UTF-8 bytes within Text; both -1 means hide the visual caret.
type IMEPreedit struct {
	Text                   string
	CursorBegin, CursorEnd int
}

// IMEUpdate is emitted atomically on the native protocol's batch boundary.
type IMEUpdate struct {
	Commit string
	// CommitPresent distinguishes an explicit empty replacement from no commit.
	CommitPresent             bool            `json:",omitempty"`
	CommitCaret               *IMECommitCaret `json:",omitempty"`
	DeleteBefore, DeleteAfter uint32
	Preedit                   IMEPreedit
}

// IMESurrounding describes an explicitly opted-in bounded editor snapshot.
// Cursor and Anchor are byte indices, never offsets into ephemeral preedit.
type IMESurrounding struct {
	Text           string
	Cursor, Anchor int
}

// ValidIMEText rejects invalid Unicode and controls for a single-line editor.
func ValidIMEText(s string) bool {
	if len(s) > MaxClipboardBytes || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ByteBoundary checks an exact boundary in already valid UTF-8.
func ByteBoundary(s string, i int) bool {
	return i >= 0 && i <= len(s) && (i == len(s) || utf8.RuneStart(s[i]))
}

// Valid reports whether the entire preedit and its cursor geometry are valid.
func (p IMEPreedit) Valid() bool {
	if len(p.Text) > 4096 || utf8.RuneCountInString(p.Text) > 256 || !ValidIMEText(p.Text) {
		return false
	}
	if p.CursorBegin == -1 && p.CursorEnd == -1 {
		return true
	}
	return ByteBoundary(p.Text, p.CursorBegin) && ByteBoundary(p.Text, p.CursorEnd)
}

// Valid reports whether all components can be evaluated as one transaction.
func (u IMEUpdate) Valid() bool {
	if u.CommitCaret != nil && (!u.HasCommit() || u.CommitCaret.Delta < -MaxClipboardBytes || u.CommitCaret.Delta > MaxClipboardBytes) {
		return false
	}
	return ValidIMEText(u.Commit) && u.Preedit.Valid() && u.DeleteBefore <= MaxClipboardBytes && u.DeleteAfter <= MaxClipboardBytes
}

// HasCommit distinguishes the native empty replacement from a preedit-only batch.
func (u IMEUpdate) HasCommit() bool { return u.CommitPresent || u.Commit != "" }

// TextPresentation is the render-only projection of a committed label and
// optional composing text. All indices are runes into the projected text.
type TextPresentation struct {
	Text                                                string
	Caret, CandidateCaret, SelectionStart, SelectionEnd int
	PreeditStart, PreeditEnd                            int
}

// TextPresentation does not modify the model label or selection. While a
// preedit is visible it visually replaces the latent selected range.
func (n *Node) TextPresentation() TextPresentation {
	p := TextPresentation{Text: n.Label, Caret: n.Caret, CandidateCaret: n.Caret, SelectionStart: n.SelectionStart, SelectionEnd: n.SelectionEnd}
	pre := n.IMEPreedit
	if n.Kind != "input" || n.IMEGeneration == 0 || pre == nil || pre.Text == "" || !pre.Valid() {
		return p
	}
	runes := []rune(n.Label)
	start, end := max(0, min(n.SelectionStart, len(runes))), max(0, min(n.SelectionEnd, len(runes)))
	if start > end {
		start, end = end, start
	}
	if start == end {
		start = max(0, min(n.Caret, len(runes)))
		end = start
	}
	p.Text = string(runes[:start]) + pre.Text + string(runes[end:])
	p.PreeditStart, p.PreeditEnd = start, start+utf8.RuneCountInString(pre.Text)
	p.SelectionStart, p.SelectionEnd = 0, 0
	if pre.CursorBegin == -1 && pre.CursorEnd == -1 {
		p.Caret = -1
		p.CandidateCaret = p.PreeditEnd
		return p
	}
	a := start + utf8.RuneCountInString(pre.Text[:pre.CursorBegin])
	b := start + utf8.RuneCountInString(pre.Text[:pre.CursorEnd])
	p.Caret = b
	p.CandidateCaret = b
	p.SelectionStart, p.SelectionEnd = min(a, b), max(a, b)
	return p
}

// DisplayLabel is the allocation-free common path for non-composing nodes.
func (n *Node) DisplayLabel() string {
	if n.IMEPreedit == nil {
		return n.Label
	}
	return n.TextPresentation().Text
}

// BuildIMESurrounding returns a bounded UTF-8 selection window only for an
// editor explicitly opting in. A too-large selection is not truncated.
func (n *Node) BuildIMESurrounding() *IMESurrounding {
	if n.Kind != "input" || !n.AllowIMESurrounding || n.IMEGeneration == 0 || n.Caret < 0 || !utf8.ValidString(n.Label) {
		return nil
	}
	const maxBytes = 4000
	r := []rune(n.Label)
	caret := max(0, min(n.Caret, len(r)))
	start, end := max(0, min(n.SelectionStart, len(r))), max(0, min(n.SelectionEnd, len(r)))
	if start > end {
		start, end = end, start
	}
	anchor := caret
	if start != end {
		if caret == start {
			anchor = end
		} else if caret == end {
			anchor = start
		} else {
			return nil
		}
	}
	c, a := len(string(r[:caret])), len(string(r[:anchor]))
	lo, hi := min(c, a), max(c, a)
	if hi-lo > maxBytes {
		return nil
	}
	from, to := 0, len(n.Label)
	if to > maxBytes {
		from = max(0, lo-(maxBytes-(hi-lo))/2)
		for from < lo && !ByteBoundary(n.Label, from) {
			from++
		}
		to = min(len(n.Label), from+maxBytes)
		for to > hi && !ByteBoundary(n.Label, to) {
			to--
		}
		if to < hi {
			return nil
		}
	}
	text := n.Label[from:to]
	if !ValidIMEText(text) {
		return nil
	}
	return &IMESurrounding{Text: text, Cursor: c - from, Anchor: a - from}
}
