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
	// Anchored and MarkOnly belong to the validated actor projection, never
	// the incoming composing text. Anchor indices address committed runes.
	Anchored, MarkOnly     bool
	AnchorStart, AnchorEnd int
	// EmptyComposition is an active, ephemeral empty replacement, rather
	// than marking the old text. VisualSelection is in projected UTF-8.
	EmptyComposition bool
	VisualSelection  IMEByteSelection
}

// IMEByteRange is an exact, ordered UTF-8 byte range in the offered context.
type IMEByteRange struct {
	Present    bool
	Start, End int
}

// IMEByteSelection retains the direction of an explicit native selection.
type IMEByteSelection struct {
	Present        bool
	Cursor, Anchor int
}

// IMEDeleteUnit identifies lengths relative to the actor's protected selection,
// not offsets in an IME query document.
type IMEDeleteUnit uint8

const (
	// IMEDeleteNone is an absent relative deletion.
	IMEDeleteNone IMEDeleteUnit = iota
	// IMEDeleteUTF16 counts UTF-16 code units.
	IMEDeleteUTF16
	// IMEDeleteScalars counts Unicode scalar values.
	IMEDeleteScalars
)

// IMERelativeDelete requests deletion outside an actor-owned selection. A
// limited connection never learns the actual document offsets.
type IMERelativeDelete struct {
	Unit          IMEDeleteUnit
	Before, After uint32
}

func (d IMERelativeDelete) valid() bool {
	switch d.Unit {
	case IMEDeleteNone:
		return d.Before == 0 && d.After == 0
	case IMEDeleteUTF16, IMEDeleteScalars:
		return d.Before <= MaxClipboardBytes && d.After <= MaxClipboardBytes
	default:
		return false
	}
}

// IMEUpdate is emitted atomically on the native protocol's batch boundary.
type IMEUpdate struct {
	Commit string
	// CommitPresent distinguishes an explicit empty replacement from no commit.
	CommitPresent             bool            `json:",omitempty"`
	CommitCaret               *IMECommitCaret `json:",omitempty"`
	DeleteBefore, DeleteAfter uint32
	RelativeDelete            IMERelativeDelete `json:",omitzero"`
	Preedit                   IMEPreedit
	// ContextRevision binds explicit ranges to the actor's exact offered
	// revision, even when several edits share the same focus generation.
	ContextRevision uint64 `json:",omitempty"`
	// Replace addresses the pre-edit context. Mark and Selection address
	// the deterministic resulting context before applying explicit selection.
	Replace, Mark IMEByteRange     `json:",omitzero"`
	Selection     IMEByteSelection `json:",omitzero"`
	// ExplicitEmptyPreedit preserves an empty composing replacement.
	ExplicitEmptyPreedit bool `json:",omitempty"`
	// VisualSelection addresses the entire projected document, including
	// the ephemeral composing text, not just the composing string.
	VisualSelection IMEByteSelection `json:",omitzero"`
}

// IMESurrounding describes an explicitly opted-in bounded editor snapshot.
// Cursor and Anchor are byte indices, never offsets into ephemeral preedit.
type IMESurrounding struct {
	Text           string
	Cursor, Anchor int
	// Cropped distinguishes a bounded window from a full document.
	Cropped                 bool
	OriginUTF16, TotalUTF16 int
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
	if p.Anchored {
		if p.AnchorStart < 0 || p.AnchorEnd < p.AnchorStart {
			return false
		}
	} else if p.MarkOnly || p.AnchorStart != 0 || p.AnchorEnd != 0 {
		return false
	}
	if p.MarkOnly && (p.Text != "" || p.EmptyComposition || p.VisualSelection.Present) {
		return false
	}
	if p.EmptyComposition && (!p.Anchored || p.Text != "") {
		return false
	}
	if !p.VisualSelection.validProjected() || (p.VisualSelection.Present && (!p.Anchored || p.MarkOnly)) {
		return false
	}
	if len(p.Text) > 4096 || utf8.RuneCountInString(p.Text) > 256 || !ValidIMEText(p.Text) {
		return false
	}
	if p.CursorBegin == -1 && p.CursorEnd == -1 {
		return true
	}
	return ByteBoundary(p.Text, p.CursorBegin) && ByteBoundary(p.Text, p.CursorEnd)
}

// ValidForLabel additionally validates actor-owned absolute projection bounds.
func (p IMEPreedit) ValidForLabel(text string) bool {
	if !p.Valid() || (p.Anchored && (!utf8.ValidString(text) || p.AnchorEnd > utf8.RuneCountInString(text))) {
		return false
	}
	if p.VisualSelection.Present {
		r := []rune(text)
		projected := string(r[:p.AnchorStart]) + p.Text + string(r[p.AnchorEnd:])
		return ByteBoundary(projected, p.VisualSelection.Cursor) && ByteBoundary(projected, p.VisualSelection.Anchor)
	}
	return true
}

func validContextOffset(n int) bool { return n >= 0 && n <= 4000 }
func (r IMEByteRange) valid() bool {
	if !r.Present {
		return r.Start == 0 && r.End == 0
	}
	return validContextOffset(r.Start) && validContextOffset(r.End) && r.Start <= r.End
}
func (s IMEByteSelection) valid() bool {
	if !s.Present {
		return s.Cursor == 0 && s.Anchor == 0
	}
	return validContextOffset(s.Cursor) && validContextOffset(s.Anchor)
}

func (s IMEByteSelection) validProjected() bool {
	if !s.Present {
		return s.Cursor == 0 && s.Anchor == 0
	}
	// A bounded context and a separate bounded preedit may be combined.
	return s.Cursor >= 0 && s.Cursor <= 8096 && s.Anchor >= 0 && s.Anchor <= 8096
}

// Valid reports whether all components can be evaluated as one transaction.
func (u IMEUpdate) Valid() bool {
	if !u.RelativeDelete.valid() {
		return false
	}
	if u.RelativeDelete.Unit != IMEDeleteNone {
		// A standalone, revisioned relative operation preserves the actor's
		// existing preedit and selection; no guessed range or combined commit.
		return u.ContextRevision != 0 && !u.HasCommit() && u.CommitCaret == nil &&
			u.DeleteBefore == 0 && u.DeleteAfter == 0 && u.Preedit == (IMEPreedit{}) &&
			u.Replace == (IMEByteRange{}) && u.Mark == (IMEByteRange{}) &&
			u.Selection == (IMEByteSelection{}) && !u.ExplicitEmptyPreedit &&
			u.VisualSelection == (IMEByteSelection{})
	}

	if u.Preedit.Anchored || u.Preedit.EmptyComposition || u.Preedit.VisualSelection.Present ||
		!u.VisualSelection.validProjected() ||
		(u.ExplicitEmptyPreedit && (!u.Mark.Present || u.Preedit.Text != "")) ||
		(u.VisualSelection.Present && (!u.Mark.Present || (u.Preedit.Text == "" && !u.ExplicitEmptyPreedit))) ||
		!u.Replace.valid() || !u.Mark.valid() || !u.Selection.valid() ||
		((u.Replace.Present || u.Mark.Present || u.Selection.Present) && u.ContextRevision == 0) ||
		(u.Replace.Present && (!u.HasCommit() || u.DeleteBefore != 0 || u.DeleteAfter != 0)) ||
		(u.Selection.Present && u.CommitCaret != nil) {
		return false
	}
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
	if n.Kind != "input" || n.IMEGeneration == 0 || pre == nil || !pre.ValidForLabel(n.Label) || (pre.Text == "" && !pre.MarkOnly && !pre.EmptyComposition) {
		return p
	}
	if pre.MarkOnly {
		p.PreeditStart, p.PreeditEnd = pre.AnchorStart, pre.AnchorEnd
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
	if pre.Anchored {
		start, end = pre.AnchorStart, pre.AnchorEnd
	}
	p.Text = string(runes[:start]) + pre.Text + string(runes[end:])
	p.PreeditStart, p.PreeditEnd = start, start+utf8.RuneCountInString(pre.Text)
	p.SelectionStart, p.SelectionEnd = 0, 0
	if pre.VisualSelection.Present {
		a := utf8.RuneCountInString(p.Text[:pre.VisualSelection.Anchor])
		b := utf8.RuneCountInString(p.Text[:pre.VisualSelection.Cursor])
		p.Caret, p.CandidateCaret = b, b
		p.SelectionStart, p.SelectionEnd = min(a, b), max(a, b)
		return p
	}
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
	r := []rune(n.Label)
	caret := max(0, min(n.Caret, len(r)))
	start, end := max(0, min(n.SelectionStart, len(r))), max(0, min(n.SelectionEnd, len(r)))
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
	return BuildIMESurrounding(n.Label, caret, anchor)
}

// BuildIMESurrounding computes a bounded context from immutable editor data.
// The caller must independently authorize disclosure.
func BuildIMESurrounding(label string, caret, anchor int) *IMESurrounding {
	const maxBytes = 4000
	if !utf8.ValidString(label) {
		return nil
	}
	r := []rune(label)
	if caret < 0 || anchor < 0 || caret > len(r) || anchor > len(r) {
		return nil
	}
	c, a := len(string(r[:caret])), len(string(r[:anchor]))
	lo, hi := min(c, a), max(c, a)
	if hi-lo > maxBytes {
		return nil
	}
	from, to := 0, len(label)
	if to > maxBytes {
		from = max(0, lo-(maxBytes-(hi-lo))/2)
		for from < lo && !ByteBoundary(label, from) {
			from++
		}
		to = min(len(label), from+maxBytes)
		for to > hi && !ByteBoundary(label, to) {
			to--
		}
		if to < hi {
			return nil
		}
	}
	text := label[from:to]
	if !ValidIMEText(text) {
		return nil
	}
	total := 0
	for _, scalar := range label {
		total++
		if scalar > 0xffff {
			total++
		}
	}
	origin := 0
	for _, scalar := range label[:from] {
		origin++
		if scalar > 0xffff {
			origin++
		}
	}
	return &IMESurrounding{Text: text, Cursor: c - from, Anchor: a - from, Cropped: from != 0 || to != len(label), OriginUTF16: origin, TotalUTF16: total}
}

// ResolveOffsets translates ordered or directional context offsets back to
// committed rune indices, verifying that the offered text is the exact
// substring at the latent selection. No offsets from an unrelated document
// or split scalar are accepted.
func (s IMESurrounding) ResolveOffsets(text string, caret, anchor, first, last int) (int, int, bool) {
	if _, _, ok := s.UTF16Selection(); !ok || !ByteBoundary(s.Text, first) || !ByteBoundary(s.Text, last) || !utf8.ValidString(text) {
		return 0, 0, false
	}
	r := []rune(text)
	if caret < 0 || anchor < 0 || caret > len(r) || anchor > len(r) {
		return 0, 0, false
	}
	base := len(string(r[:caret])) - s.Cursor
	if base < 0 || base > len(text) || len(s.Text) > len(text)-base ||
		!ByteBoundary(text, base) || text[base:base+len(s.Text)] != s.Text ||
		len(string(r[:anchor])) != base+s.Anchor {
		return 0, 0, false
	}
	return utf8.RuneCountInString(text[:base+first]), utf8.RuneCountInString(text[:base+last]), true
}
