package behavior

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// EditorSelection owns rune-indexed selection and a revision for pending edits.
// It has no platform or application state; the caller supplies the committed text.
type EditorSelection struct {
	Caret, Anchor int
	Revision      uint64
}

// Clamp bounds both endpoints after a model projection.
func (s *EditorSelection) Clamp(text string) {
	n := utf8.RuneCountInString(text)
	s.Caret = max(0, min(s.Caret, n))
	s.Anchor = max(0, min(s.Anchor, n))
}

// Move changes the selection or collapses it to a cursor.
func (s *EditorSelection) Move(to int, extend bool, text string) {
	s.Caret = max(0, min(to, utf8.RuneCountInString(text)))
	if !extend {
		s.Anchor = s.Caret
	}
	s.Revision++
}

// Range returns normalized selection bounds.
func (s EditorSelection) Range() (int, int) { return min(s.Caret, s.Anchor), max(s.Caret, s.Anchor) }

// Selected returns an immutable copy of the selected text.
func (s EditorSelection) Selected(text string) string {
	s.Clamp(text)
	a, b := s.Range()
	return string([]rune(text)[a:b])
}

// Replace performs one atomic bounded edit. A single-line editor normalizes
// line breaks and tabs to spaces on paste, rejecting other control characters.
func (s *EditorSelection) Replace(text, add string, limit int, paste bool) (string, bool) {
	if !utf8.ValidString(add) || strings.ContainsRune(add, 0) {
		return text, false
	}
	if paste {
		add = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(add)
	}
	for _, r := range add {
		if unicode.IsControl(r) {
			return text, false
		}
	}
	s.Clamp(text)
	a, b := s.Range()
	old := []rune(text)
	insert := []rune(add)
	if len(old)-(b-a)+len(insert) > limit {
		return text, false
	}
	result := string(old[:a]) + add + string(old[b:])
	s.Move(a+len(insert), false, result)
	return result, true
}

// ApplyIME evaluates one atomic single-line IME edit. The delete lengths are
// exact UTF-8 bytes outside the latent selection. A commit replaces that
// selection; deletion without a commit retains the selected text. No
// partially valid edit mutates selection or the committed value.
func (s *EditorSelection) ApplyIME(text, commit string, before, after uint32, limit int) (string, bool) {
	if !utf8.ValidString(text) || !utf8.ValidString(commit) || strings.ContainsRune(commit, 0) {
		return text, false
	}
	for _, r := range commit {
		if unicode.IsControl(r) {
			return text, false
		}
	}
	if before == 0 && after == 0 && commit == "" {
		return text, true
	}
	next := *s
	next.Clamp(text)
	r := []rune(text)
	a, b := next.Range()
	left, right := len(string(r[:a])), len(string(r[:b]))
	if uint64(before) > uint64(left) || uint64(after) > uint64(len(text)-right) {
		return text, false
	}
	lo, hi := left-int(before), right+int(after)
	boundary := func(i int) bool { return i == len(text) || utf8.RuneStart(text[i]) }
	if !boundary(lo) || !boundary(hi) {
		return text, false
	}
	if commit != "" {
		next.Caret = utf8.RuneCountInString(text[:hi])
		next.Anchor = utf8.RuneCountInString(text[:lo])
		v, ok := next.Replace(text, commit, limit, false)
		if !ok {
			return text, false
		}
		*s = next
		return v, true
	}
	v := text[:lo] + text[left:right] + text[hi:]
	if utf8.RuneCountInString(v) > limit {
		return text, false
	}
	removed := utf8.RuneCountInString(text[lo:left])
	next.Caret -= removed
	next.Anchor -= removed
	next.Revision++
	*s = next
	return v, true
}
