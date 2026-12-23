package behavior

import (
	"strings"
	"unicode"
)

// InputHistory models shell-like navigation, including recovery of the unsubmitted
// draft when navigating back down beyond the newest committed entry.
type InputHistory struct {
	entries []string
	draft   string
	cursor  int
	limit   int
}

// NewInputHistory creates a bounded history for submitted text.
func NewInputHistory(limit int) *InputHistory { return &InputHistory{limit: limit} }

// Entries returns the saved inputs in history order.
func (h *InputHistory) Entries() []string { return append([]string(nil), h.entries...) }

// Push records an input and reports whether it was added.
func (h *InputHistory) Push(value string) bool {
	if strings.TrimSpace(value) == "" {
		h.Reset("")
		return false
	}
	if len(h.entries) > 0 && h.entries[len(h.entries)-1] == value {
		h.Reset("")
		return false
	}
	h.entries = append(h.entries, value)
	if h.limit > 0 && len(h.entries) > h.limit {
		h.entries = append([]string(nil), h.entries[len(h.entries)-h.limit:]...)
	}
	h.Reset("")
	return true
}

// Reset ends history navigation and sets the draft to restore.
func (h *InputHistory) Reset(draft string) { h.cursor = len(h.entries); h.draft = draft }

// Previous moves to an older entry while preserving the current draft.
func (h *InputHistory) Previous(currentDraft string) (string, bool) {
	if len(h.entries) == 0 || h.cursor <= 0 {
		return currentDraft, false
	}
	if h.cursor == len(h.entries) {
		h.draft = currentDraft
	}
	h.cursor--
	return h.entries[h.cursor], true
}

// Next moves toward newer entries and eventually restores the draft.
func (h *InputHistory) Next() (string, bool) {
	if h.cursor >= len(h.entries) {
		return h.draft, false
	}
	h.cursor++
	if h.cursor == len(h.entries) {
		return h.draft, true
	}
	return h.entries[h.cursor], true
}

// TextKey is platform-independent input metadata. A native adapter must set
// Composing from actual IME state (and emit committed text separately).
type TextKey struct {
	Text                              string
	Ctrl, Alt, Meta, Shift, Composing bool
}

// IsComposing reports whether a key event is part of text composition.
func IsComposing(event TextKey) bool { return event.Composing }

// IsTypeaheadKey reports whether a key can contribute to a typeahead query.
func IsTypeaheadKey(event TextKey) bool {
	if event.Ctrl || event.Alt || event.Meta || event.Composing || event.Text == "" {
		return false
	}
	for _, r := range event.Text {
		if !unicode.IsPrint(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// LabelOf prefers the explicitly supplied accessible name, then the visible
// label, then fallback text. It does not inspect a DOM or operating system.
func LabelOf(accessibleName, visibleLabel, fallback string) string {
	for _, s := range []string{accessibleName, visibleLabel, fallback} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return ""
}

// ToLocale normalizes common BCP-47/ POSIX locale IDs without consulting the
// operating system: en_US.UTF-8 -> en-US, zh_hant_tw -> zh-Hant-TW.
// It does not validate the IANA language registry.
func ToLocale(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	if s == "" || s == "C" || s == "POSIX" {
		return ""
	}
	parts := strings.Split(strings.ReplaceAll(s, "_", "-"), "-")
	for i, p := range parts {
		if p == "" || len(p) > 8 {
			return ""
		}
		for _, r := range p {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
				return ""
			}
		}
		if i == 0 {
			if len(p) < 2 {
				return ""
			}
			for _, r := range p {
				if r >= '0' && r <= '9' {
					return ""
				}
			}
			parts[i] = strings.ToLower(p)
		} else if len(p) == 4 && unicode.IsLetter(rune(p[0])) {
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		} else if len(p) == 2 {
			parts[i] = strings.ToUpper(p)
		} else {
			parts[i] = strings.ToLower(p)
		}
	}
	return strings.Join(parts, "-")
}

// UserLocale uses explicitly injected preferred locale tags and fallback.
func UserLocale(preferred []string, fallback string) string {
	for _, s := range preferred {
		if l := ToLocale(s); l != "" {
			return l
		}
	}
	if l := ToLocale(fallback); l != "" {
		return l
	}
	return "en"
}

// PageLocale resolves scoped direction/language configuration without DOM.
func PageLocale(scope, page, user string) string {
	return UserLocale([]string{scope, page}, user)
}

// RuneRange indexes Unicode code points using half-open bounds. Consumers
// that address UTF-8 bytes should translate rune offsets at the view boundary.
type RuneRange struct{ Start, End int }

// MatchSegment marks a run of text as matching or surrounding a query.
type MatchSegment struct {
	Text    string
	Matched bool
}

// fuzzyPositions selects a deterministic subsequence, preferring full
// substring matches, then a greedy minimum-window subsequence from each start.
// This is bounded by the text/query length; it uses Unicode simple case folding.
func fuzzyPositions(query, text string) ([]int, int, bool) {
	q := []rune(strings.TrimSpace(query))
	r := []rune(text)
	if len(q) == 0 {
		return nil, 0, true
	}
	if len(q) > len(r) {
		return nil, 0, false
	}
	eq := func(a, b rune) bool {
		if a == b || unicode.ToLower(a) == unicode.ToLower(b) {
			return true
		}
		for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
			if f == b {
				return true
			}
		}
		return false
	}
	bestScore := 0
	var best []int
	for start := 0; start < len(r); start++ {
		if !eq(q[0], r[start]) {
			continue
		}
		pos := []int{start}
		for i, j := start+1, 1; i < len(r) && j < len(q); i++ {
			if eq(q[j], r[i]) {
				pos = append(pos, i)
				j++
			}
		}
		if len(pos) != len(q) {
			continue
		}
		gap := pos[len(pos)-1] - start + 1 - len(q)
		// Exact prefix, consecutive and word boundary hits rank above diffuse matches.
		score := len(q)*20 - gap*4 - start
		if start == 0 {
			score += 20
		} else if !unicode.IsLetter(r[start-1]) && !unicode.IsDigit(r[start-1]) {
			score += 12
		}
		if gap == 0 {
			score += 30
		}
		if len(q) == len(r) {
			score += 50
		}
		for i := 1; i < len(pos); i++ {
			if pos[i] == pos[i-1]+1 {
				score += 4
			}
		}
		if best == nil || score > bestScore {
			best = pos
			bestScore = score
		}
	}
	return best, bestScore, best != nil
}

// FuzzyScore scores a query against text and reports whether it matched.
func FuzzyScore(query, text string) (int, bool) {
	_, score, ok := fuzzyPositions(query, text)
	return score, ok
}

// MatchRanges returns matched spans in rune coordinates.
func MatchRanges(query, text string) []RuneRange {
	pos, _, ok := fuzzyPositions(query, text)
	if !ok || len(pos) == 0 {
		return nil
	}
	out := []RuneRange{{pos[0], pos[0] + 1}}
	for _, i := range pos[1:] {
		if i == out[len(out)-1].End {
			out[len(out)-1].End = i + 1
		} else {
			out = append(out, RuneRange{i, i + 1})
		}
	}
	return out
}

// MatchSegments splits text into matched and unmatched runs for highlighting.
func MatchSegments(query, text string) []MatchSegment {
	r := []rune(text)
	ranges := MatchRanges(query, text)
	if len(r) == 0 {
		return nil
	}
	var out []MatchSegment
	p := 0
	for _, v := range ranges {
		if p < v.Start {
			out = append(out, MatchSegment{string(r[p:v.Start]), false})
		}
		out = append(out, MatchSegment{string(r[v.Start:v.End]), true})
		p = v.End
	}
	if p < len(r) {
		out = append(out, MatchSegment{string(r[p:]), false})
	}
	return out
}
