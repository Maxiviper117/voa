package textdoc

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// UTF16Length returns the number of UTF-16 code units in a valid UTF-8 string.
// Native range APIs on Android and macOS count code units, not Unicode scalars.
func UTF16Length(text string) (int, bool) {
	if !utf8.ValidString(text) {
		return 0, false
	}
	n := 0
	for _, r := range text {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n, true
}

// UTF16ToByte converts an exact UTF-16 scalar boundary to a UTF-8 byte offset.
// An offset in the middle of a surrogate pair is not a valid editor boundary.
func UTF16ToByte(text string, units int) (int, bool) {
	if units < 0 || !utf8.ValidString(text) {
		return 0, false
	}
	at := 0
	for offset, r := range text {
		if units == at {
			return offset, true
		}
		at++
		if r > 0xffff {
			at++
		}
		if units < at {
			return 0, false
		}
	}
	if units == at {
		return len(text), true
	}
	return 0, false
}

// ByteToUTF16 converts a UTF-8 byte boundary to the matching UTF-16 offset.
func ByteToUTF16(text string, offset int) (int, bool) {
	if offset < 0 || offset > len(text) || !utf8.ValidString(text) || offset < len(text) && !utf8.RuneStart(text[offset]) {
		return 0, false
	}
	return UTF16Length(text[:offset])
}

// UTF16Range converts a native location/length pair to exact UTF-8 byte bounds.
// Validation happens before adding the length to avoid integer overflow.
func UTF16Range(text string, start, length int) (int, int, bool) {
	n, ok := UTF16Length(text)
	if !ok || start < 0 || start > n || length < 0 || length > n-start {
		return 0, 0, false
	}
	a, ok := UTF16ToByte(text, start)
	b, valid := UTF16ToByte(text, start+length)
	return a, b, ok && valid
}

// DecodeUTF16Strict imports native code units without silently substituting
// replacement characters for a malformed or truncated surrogate pair.
func DecodeUTF16Strict(units []uint16) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(units); i++ {
		r := rune(units[i])
		if 0xd800 <= r && r <= 0xdbff {
			if i+1 >= len(units) || units[i+1] < 0xdc00 || units[i+1] > 0xdfff {
				return "", false
			}
			i++
			r = utf16.DecodeRune(r, rune(units[i]))
		} else if 0xdc00 <= r && r <= 0xdfff {
			return "", false
		}
		b.WriteRune(r)
	}
	return b.String(), true
}

// RelativeCaret is a native post-commit caret request. Delta is in UTF-16 code
// units relative to the beginning or end of the inserted text.
type RelativeCaret struct {
	FromEnd bool
	Delta   int
}

// ResolveCaret returns the requested rune index in the resulting text. Native
// requests outside the document are clamped; a half-surrogate request is
// rejected, allowing the caller to reject the entire edit atomically.
func ResolveCaret(text string, insertStart, insertEnd int, caret RelativeCaret) (int, bool) {
	if insertStart > insertEnd {
		return 0, false
	}
	a, ok := ByteToUTF16(text, insertStart)
	b, valid := ByteToUTF16(text, insertEnd)
	total, good := UTF16Length(text)
	if !ok || !valid || !good {
		return 0, false
	}
	base := a
	if caret.FromEnd {
		base = b
	}
	target := base
	switch {
	case caret.Delta < -base:
		target = 0
	case caret.Delta > total-base:
		target = total
	default:
		target += caret.Delta
	}
	offset, ok := UTF16ToByte(text, target)
	if !ok {
		return 0, false
	}
	return utf8.RuneCountInString(text[:offset]), true
}

// SurroundingDeleteBounds finds exact UTF-8 boundaries outside the protected
// selection/composition interval. Counts clamp to the document, but a UTF-16
// request landing inside a surrogate pair rejects the whole operation.
func SurroundingDeleteBounds(text string, lo, hi, before, after int, scalars bool) (left, right int, ok bool) {
	if before < 0 || after < 0 || lo > hi || !utf8.ValidString(text) ||
		lo < 0 || hi > len(text) || (lo < len(text) && !utf8.RuneStart(text[lo])) ||
		(hi < len(text) && !utf8.RuneStart(text[hi])) {
		return 0, 0, false
	}
	left, right = lo, hi
	if scalars {
		for i := 0; i < before && left > 0; i++ {
			_, n := utf8.DecodeLastRuneInString(text[:left])
			left -= n
		}
		for i := 0; i < after && right < len(text); i++ {
			_, n := utf8.DecodeRuneInString(text[right:])
			right += n
		}
		return left, right, true
	}
	l, _ := ByteToUTF16(text, lo)
	h, _ := ByteToUTF16(text, hi)
	n, _ := UTF16Length(text)
	left, a := UTF16ToByte(text, l-min(l, before))
	right, b := UTF16ToByte(text, h+min(n-h, after))
	return left, right, a && b
}
