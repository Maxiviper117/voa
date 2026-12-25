// Package imeowner owns the synchronous native view of one presented text
// editor. It does not access application signals or mutate the model.
package imeowner

import (
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/textdoc"
)

type state struct {
	text              string // committed candidate; composing text remains separate
	caret, anchor     int    // latent byte selection in text
	marked, ephemeral bool
	lo, hi            int // reserved committed range
	preedit           string
	vc, va            int // directional byte selection in projected document
}

func (s state) projected() string {
	if !s.ephemeral {
		return s.text
	}
	return s.text[:s.lo] + s.preedit + s.text[s.hi:]
}

func (s state) visualMark() (int, int) {
	if s.ephemeral {
		return s.lo, s.lo + len(s.preedit)
	}
	return s.lo, s.hi
}

// Projected endpoints inside a composing string collapse to the reserved
// range boundary for the latent selection; the exact native directional
// selection is retained independently in the visual projection.
func (s state) latent(i int) int {
	if !s.ephemeral || i <= s.lo {
		return i
	}
	if i >= s.lo+len(s.preedit) {
		return s.hi + i - s.lo - len(s.preedit)
	}
	return s.lo
}
func (s *state) selectBytes(c, a int) {
	s.vc, s.va = c, a
	s.caret, s.anchor = s.latent(c), s.latent(a)
}

func (s *state) clearMark() {
	s.marked, s.ephemeral = false, false
	s.lo, s.hi = 0, 0
	s.preedit = ""
}
func (s *state) materialize() {
	text := s.projected()
	s.clearMark()
	s.text = text
	s.caret, s.anchor = s.vc, s.va
}
func (s state) replacement() (int, int) {
	if s.marked {
		return s.lo, s.hi
	}
	return min(s.caret, s.anchor), max(s.caret, s.anchor)
}
func validText(s string) bool      { return scene.ValidIMEText(s) && len(s) <= 4000 }
func validCommitted(s string) bool { return validText(s) && utf8.RuneCountInString(s) <= 256 }
func validCompose(s string) bool {
	return scene.ValidIMEText(s) && len(s) <= 4096 && utf8.RuneCountInString(s) <= 256
}
func runeByte(s string, r int) (int, bool) {
	if r < 0 {
		return 0, false
	}
	for i := range s {
		if r == 0 {
			return i, true
		}
		r--
	}
	return len(s), r == 0
}
func position(s string, lo, hi, relative int) (int, bool) {
	if relative < -scene.MaxClipboardBytes || relative > scene.MaxClipboardBytes {
		return 0, false
	}
	r, ok := textdoc.ResolveCaret(s, lo, hi, scene.AndroidCommitCaret(relative))
	if !ok {
		return 0, false
	}
	return runeByte(s, r)
}

func (s *state) compose(v string, relative int) bool {
	if !validCompose(v) {
		return false
	}
	lo, hi := s.replacement()
	s.marked, s.ephemeral = true, true
	s.lo, s.hi, s.preedit = lo, hi, v
	i, ok := position(s.projected(), lo, lo+len(v), relative)
	if !ok {
		return false
	}
	s.selectBytes(i, i)
	return true
}
func (s *state) commit(v string, relative int) bool {
	if !validCompose(v) {
		return false
	}
	lo, hi := s.replacement()
	result := s.text[:lo] + v + s.text[hi:]
	if !validCommitted(result) {
		return false
	}
	i, ok := position(result, lo, lo+len(v), relative)
	if !ok {
		return false
	}
	s.text = result
	s.clearMark()
	s.selectBytes(i, i)
	return true
}

// Re-mark the exact visible text, preserving the still-ephemeral overlap.
// Text that falls outside a new composing region is no longer composing;
// materialize only those portions, not the still-marked region.
func (s *state) markBytes(a, b int) bool {
	p := s.projected()
	if !scene.ByteBoundary(p, a) || !scene.ByteBoundary(p, b) || a > b {
		return false
	}
	if a == b {
		old := s.text
		s.materialize()
		return old == s.text || validCommitted(s.text)
	}
	if !s.ephemeral {
		s.marked = true
		s.lo, s.hi = a, b
		return true
	}
	x, y := s.visualMark()
	if a >= y || b <= x {
		s.materialize()
		if !validCommitted(s.text) {
			return false
		}
		s.marked = true
		s.lo, s.hi = a, b
		return true
	}
	prefix := s.preedit[:max(0, a-x)]
	suffix := s.preedit[min(len(s.preedit), b-x):]
	reserved := s.text[s.lo:s.hi]
	newText := s.text[:s.lo] + prefix + reserved + suffix + s.text[s.hi:]
	if newText != s.text && !validCommitted(newText) {
		return false
	}
	left := a
	if a > x {
		left = x + len(prefix)
	}
	right := x + len(prefix) + len(reserved)
	if b > y {
		right += b - y
	}
	newPre := p[a:b]
	if !validCompose(newPre) {
		return false
	}
	s.text, s.lo, s.hi, s.preedit = newText, left, right, newPre
	s.selectBytes(s.vc, s.va)
	return true
}

func (s *state) delete(before, after int, scalars bool) bool {
	if before < 0 || after < 0 {
		return false
	}
	p := s.projected()
	lo, hi := min(s.vc, s.va), max(s.vc, s.va)
	if s.marked {
		x, y := s.visualMark()
		lo, hi = min(lo, x), max(hi, y)
	}
	left, right := lo, hi
	if scalars {
		for i := 0; i < before && left > 0; i++ {
			_, n := utf8.DecodeLastRuneInString(p[:left])
			left -= n
		}
		for i := 0; i < after && right < len(p); i++ {
			_, n := utf8.DecodeRuneInString(p[right:])
			right += n
		}
	} else {
		l, _ := textdoc.ByteToUTF16(p, lo)
		h, _ := textdoc.ByteToUTF16(p, hi)
		n, _ := textdoc.UTF16Length(p)
		var a, b bool
		left, a = textdoc.UTF16ToByte(p, l-min(l, before))
		right, b = textdoc.UTF16ToByte(p, h+min(n-h, after))
		if !a || !b {
			return false
		}
	}
	// Both deletion intervals are outside the union of selection and
	// composing range. The right interval starts beyond the reserved
	// committed span even when projected composing text is empty.
	delta := 0
	if s.ephemeral {
		delta = s.hi - s.lo - len(s.preedit)
	}
	result := s.text[:left] + s.text[lo:hi+delta] + s.text[right+delta:]
	if result != s.text && !validCommitted(result) {
		return false
	}
	s.text = result
	removed := lo - left
	if s.marked {
		s.lo -= removed
		s.hi -= removed
	}
	s.selectBytes(s.vc-removed, s.va-removed)
	return true
}

// Offered state is parsed from the exact displayed actor snapshot, not from
// a platform's cached copy of an earlier revision.
func fromFocus(f scene.IMEFocus) (state, bool) {
	c := f.Surrounding
	if c == nil || c.Cropped || c.OriginUTF16 != 0 {
		return state{}, false
	}
	n, ok := textdoc.UTF16Length(c.Text)
	if _, _, good := c.UTF16Selection(); !ok || !good || c.TotalUTF16 != n {
		return state{}, false
	}
	s := state{text: c.Text, caret: c.Cursor, anchor: c.Anchor, vc: c.Cursor, va: c.Anchor}
	p := f.Preedit
	if p == nil {
		return s, true
	}
	if !p.ValidForLabel(c.Text) {
		return state{}, false
	}
	s.marked = true
	s.ephemeral = !p.MarkOnly
	s.lo, s.hi = min(c.Cursor, c.Anchor), max(c.Cursor, c.Anchor)
	if p.Anchored {
		var a, b bool
		s.lo, a = runeByte(c.Text, p.AnchorStart)
		s.hi, b = runeByte(c.Text, p.AnchorEnd)
		if !a || !b {
			return state{}, false
		}
	}
	if s.ephemeral {
		s.preedit = p.Text
		if p.VisualSelection.Present {
			s.vc, s.va = p.VisualSelection.Cursor, p.VisualSelection.Anchor
		} else {
			if p.CursorBegin < 0 || p.CursorEnd < 0 {
				return state{}, false
			}
			s.vc, s.va = s.lo+p.CursorEnd, s.lo+p.CursorBegin
		}
	}
	return s, true
}

// A minimal exact scalar-boundary diff encodes the ordered native batch into
// one committed replacement; it does not infer an edit from model state.
func replacement(old, next string) (int, int, string) {
	start := 0
	for start < len(old) && start < len(next) {
		a, an := utf8.DecodeRuneInString(old[start:])
		b, bn := utf8.DecodeRuneInString(next[start:])
		if a != b || an != bn {
			break
		}
		start += an
	}
	a, b := len(old), len(next)
	for a > start && b > start {
		ar, an := utf8.DecodeLastRuneInString(old[start:a])
		br, bn := utf8.DecodeLastRuneInString(next[start:b])
		if ar != br || an != bn {
			break
		}
		a -= an
		b -= bn
	}
	return start, a, next[start:b]
}
func (s state) update(base state, rev uint64) scene.IMEUpdate {
	u := scene.IMEUpdate{ContextRevision: rev, Selection: scene.IMEByteSelection{Present: true, Cursor: s.caret, Anchor: s.anchor}, Mark: scene.IMEByteRange{Present: true}}
	if s.text != base.text {
		a, b, v := replacement(base.text, s.text)
		u.CommitPresent, u.Commit = true, v
		u.Replace = scene.IMEByteRange{Present: true, Start: a, End: b}
	}
	if s.marked {
		u.Mark.Start, u.Mark.End = s.lo, s.hi
		if s.ephemeral {
			u.Preedit = scene.IMEPreedit{Text: s.preedit}
			u.ExplicitEmptyPreedit = s.preedit == ""
			u.VisualSelection = scene.IMEByteSelection{Present: true, Cursor: s.vc, Anchor: s.va}
		}
	}
	return u
}
