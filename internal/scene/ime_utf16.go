package scene

import (
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/textdoc"
)

// IMECommitCaret specifies a UTF-16 relative selection collapse after a commit.
// This is separate from the composing-string cursor.
type IMECommitCaret = textdoc.RelativeCaret

// IMEPreeditFromUTF16 converts native Android/macOS composition cursor ranges.
func IMEPreeditFromUTF16(text string, begin, end int) (IMEPreedit, bool) {
	p := IMEPreedit{Text: text}
	if begin == -1 && end == -1 {
		p.CursorBegin, p.CursorEnd = -1, -1
		return p, p.Valid()
	}
	var a, b bool
	p.CursorBegin, a = textdoc.UTF16ToByte(text, begin)
	p.CursorEnd, b = textdoc.UTF16ToByte(text, end)
	return p, a && b && p.Valid()
}

// UTF16Selection presents only the opted-in surrounding snapshot, in the
// native units used by Cocoa NSTextInputClient and Android InputConnection.
func (s IMESurrounding) UTF16Selection() (int, int, bool) {
	cursor, ok := textdoc.ByteToUTF16(s.Text, s.Cursor)
	anchor, valid := textdoc.ByteToUTF16(s.Text, s.Anchor)
	return cursor, anchor, ok && valid && ValidIMEText(s.Text) && len(s.Text) <= 4000
}

// UTF16Deletion converts native lengths outside the selection to exact UTF-8
// deletion lengths. Requests that exceed the offered snapshot or split a
// surrogate pair are rejected, never partially applied.
func (s IMESurrounding) UTF16Deletion(before, after int) (uint32, uint32, bool) {
	cursor, anchor, ok := s.UTF16Selection()
	n, valid := textdoc.UTF16Length(s.Text)
	lo, hi := min(cursor, anchor), max(cursor, anchor)
	if !ok || !valid || before < 0 || before > lo || after < 0 || after > n-hi {
		return 0, 0, false
	}
	a, aok := textdoc.UTF16ToByte(s.Text, lo-before)
	b, bok := textdoc.UTF16ToByte(s.Text, hi+after)
	if !aok || !bok {
		return 0, 0, false
	}
	return uint32(min(s.Cursor, s.Anchor) - a), uint32(b - max(s.Cursor, s.Anchor)), true
}

// CodePointDeletion implements native deletion APIs that count Unicode scalar
// values rather than UTF-16 units.
func (s IMESurrounding) CodePointDeletion(before, after int) (uint32, uint32, bool) {
	if _, _, ok := s.UTF16Selection(); !ok || before < 0 || after < 0 {
		return 0, 0, false
	}
	lo, hi := min(s.Cursor, s.Anchor), max(s.Cursor, s.Anchor)
	a, b := lo, hi
	for i := 0; i < before; i++ {
		if a == 0 {
			return 0, 0, false
		}
		_, size := utf8.DecodeLastRuneInString(s.Text[:a])
		a -= size
	}
	for i := 0; i < after; i++ {
		if b == len(s.Text) {
			return 0, 0, false
		}
		_, size := utf8.DecodeRuneInString(s.Text[b:])
		b += size
	}
	return uint32(lo - a), uint32(b - hi), true
}

// UTF16Replacement converts a native replacement range covering the latent
// selection into surrounding deletions plus the ordinary commit. Disjoint
// replacement ranges require an explicit range transaction, not guessing.
func (s IMESurrounding) UTF16Replacement(start, length int) (uint32, uint32, bool) {
	if _, _, ok := s.UTF16Selection(); !ok {
		return 0, 0, false
	}
	a, b, ok := textdoc.UTF16Range(s.Text, start, length)
	lo, hi := min(s.Cursor, s.Anchor), max(s.Cursor, s.Anchor)
	if !ok || a > lo || b < hi {
		return 0, 0, false
	}
	return uint32(lo - a), uint32(b - hi), true
}

// UTF16ExplicitRange converts any exact native range in the offered context,
// including one disjoint from the selected text.
func (s IMESurrounding) UTF16ExplicitRange(start, length int) (IMEByteRange, bool) {
	if _, _, ok := s.UTF16Selection(); !ok {
		return IMEByteRange{}, false
	}
	a, b, ok := textdoc.UTF16Range(s.Text, start, length)
	if !ok {
		return IMEByteRange{}, false
	}
	return IMEByteRange{Present: true, Start: a, End: b}, true
}

// UTF16ExplicitSelection converts a directional native selection in the offered context.
func (s IMESurrounding) UTF16ExplicitSelection(cursor, anchor int) (IMEByteSelection, bool) {
	if _, _, ok := s.UTF16Selection(); !ok {
		return IMEByteSelection{}, false
	}
	c, ok := textdoc.UTF16ToByte(s.Text, cursor)
	a, valid := textdoc.UTF16ToByte(s.Text, anchor)
	if !ok || !valid {
		return IMEByteSelection{}, false
	}
	return IMEByteSelection{Present: true, Cursor: c, Anchor: a}, true
}

// AndroidCommitCaret normalizes InputConnection's cursor-position convention:
// positive values are relative to the end minus one; non-positive values
// are relative to the beginning of the committed text.
func AndroidCommitCaret(position int) IMECommitCaret {
	if position > 0 {
		return IMECommitCaret{FromEnd: true, Delta: position - 1}
	}
	return IMECommitCaret{Delta: position}
}

// IMEWire describes the small scalar prefix of a native queue record. The
// immutable payload concatenates commit and preedit UTF-8 bytes. This ABI is
// independent of platform and preserves explicit-empty and native caret flags.
type IMEWire struct {
	CommitSize, DeleteBefore, DeleteAfter                                          uint32
	Begin, End                                                                     int
	CommitPresent                                                                  bool
	CaretMode, CaretDelta                                                          int // 0 absent, 1 from insertion start, 2 from end.
	ContextRevision                                                                uint64
	RangeFlags                                                                     int // 1 replacement, 2 mark, 4 selection, 8 visual selection, 16 empty preedit
	ReplaceStart, ReplaceEnd, MarkStart, MarkEnd, SelectionCursor, SelectionAnchor int
	VisualCursor, VisualAnchor                                                     int
}

// EncodeIMEUpdate creates an owned native FIFO payload description.
func EncodeIMEUpdate(u IMEUpdate) (string, IMEWire, bool) {
	// The desktop C FIFO does not carry actor-relative private deletion.
	if u.RelativeDelete.Unit != IMEDeleteNone || !u.Valid() || len(u.Commit)+len(u.Preedit.Text) > MaxClipboardBytes {
		return "", IMEWire{}, false
	}
	wire := IMEWire{CommitSize: uint32(len(u.Commit)), DeleteBefore: u.DeleteBefore, DeleteAfter: u.DeleteAfter, Begin: u.Preedit.CursorBegin, End: u.Preedit.CursorEnd, CommitPresent: u.CommitPresent}
	if c := u.CommitCaret; c != nil {
		wire.CaretMode = 1
		if c.FromEnd {
			wire.CaretMode = 2
		}
		wire.CaretDelta = c.Delta
	}
	wire.ContextRevision = u.ContextRevision
	if u.Replace.Present {
		wire.RangeFlags |= 1
		wire.ReplaceStart, wire.ReplaceEnd = u.Replace.Start, u.Replace.End
	}
	if u.Mark.Present {
		wire.RangeFlags |= 2
		wire.MarkStart, wire.MarkEnd = u.Mark.Start, u.Mark.End
	}
	if u.Selection.Present {
		wire.RangeFlags |= 4
		wire.SelectionCursor, wire.SelectionAnchor = u.Selection.Cursor, u.Selection.Anchor
	}
	if u.VisualSelection.Present {
		wire.RangeFlags |= 8
		wire.VisualCursor, wire.VisualAnchor = u.VisualSelection.Cursor, u.VisualSelection.Anchor
	}
	if u.ExplicitEmptyPreedit {
		wire.RangeFlags |= 16
	}
	return u.Commit + u.Preedit.Text, wire, true
}

// DecodeIMEUpdate preserves corrupt batches as invalid editor transactions
// rather than dropping them silently and leaving stale composition visible.
func DecodeIMEUpdate(text string, w IMEWire) IMEUpdate {
	u := IMEUpdate{DeleteBefore: w.DeleteBefore, DeleteAfter: w.DeleteAfter, CommitPresent: w.CommitPresent}
	if uint64(w.CommitSize) > uint64(len(text)) || len(text) > MaxClipboardBytes || w.CaretMode < 0 || w.CaretMode > 2 || w.RangeFlags < 0 || w.RangeFlags > 31 {
		u.Preedit = IMEPreedit{CursorBegin: -2, CursorEnd: -2}
		return u
	}
	n := int(w.CommitSize)
	u.Commit = text[:n]
	u.Preedit = IMEPreedit{Text: text[n:], CursorBegin: w.Begin, CursorEnd: w.End}
	if w.CaretMode != 0 {
		u.CommitCaret = &IMECommitCaret{FromEnd: w.CaretMode == 2, Delta: w.CaretDelta}
	}
	u.ContextRevision = w.ContextRevision
	u.Replace = IMEByteRange{Present: w.RangeFlags&1 != 0, Start: w.ReplaceStart, End: w.ReplaceEnd}
	u.Mark = IMEByteRange{Present: w.RangeFlags&2 != 0, Start: w.MarkStart, End: w.MarkEnd}
	u.Selection = IMEByteSelection{Present: w.RangeFlags&4 != 0, Cursor: w.SelectionCursor, Anchor: w.SelectionAnchor}
	u.VisualSelection = IMEByteSelection{Present: w.RangeFlags&8 != 0, Cursor: w.VisualCursor, Anchor: w.VisualAnchor}
	u.ExplicitEmptyPreedit = w.RangeFlags&16 != 0
	return u
}
