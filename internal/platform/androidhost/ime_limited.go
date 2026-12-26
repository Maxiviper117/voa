package androidhost

import (
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/scene"
)

const limitedCapacity = 32

type limitedEntry struct {
	order  uint64
	update scene.IMEUpdate
}

type limitedLane struct {
	// Only native-provided composing text, never the application document.
	composition string
	draft       scene.IMEUpdate
	dirty       bool
	pending     []limitedEntry
}

func (h *Host) flushLimitedLocked() {
	l := &h.ime.limited
	if l.dirty {
		h.order++
		l.pending = append(l.pending, limitedEntry{h.order, l.draft})
		l.draft, l.dirty = scene.IMEUpdate{}, false
	}
	h.takeIMELocked()
}

// editLimitedLocked supports only native-supplied text at the actor's current
// selection. No absolute offsets, surrounding deletion, or speculated
// selection can be validated without the complete opted-in query document.
func (h *Host) editLimitedLocked(op IMEOperation, text string, a, b int) bool {
	l := &h.ime.limited
	switch op {
	case IMEBegin:
		if h.ime.depth >= 32 || len(l.pending) >= limitedCapacity {
			return false
		}
		h.ime.depth++
		return true
	case IMEEnd:
		if h.ime.depth == 0 {
			return false
		}
		h.ime.depth--
		if h.ime.depth == 0 {
			h.flushLimitedLocked()
		}
		return true
	case IMECompose, IMECommit, IMEFinish:
		if len(l.pending) >= limitedCapacity {
			return false
		}
	default:
		return false
	}
	// Only after-insertion caret placement is defined without offsets.
	if op != IMEFinish && (a != 1 || b != 0 || !scene.ValidIMEText(text) || utf8.RuneCountInString(text) > 256) {
		return false
	}
	u, composition := l.draft, l.composition
	switch op {
	case IMECompose:
		composition = text
		u.Preedit = scene.IMEPreedit{Text: text, CursorBegin: len(text), CursorEnd: len(text)}
	case IMECommit, IMEFinish:
		if op == IMEFinish {
			if composition == "" {
				return true
			}
			text = composition
		}
		u.Commit += text
		u.CommitPresent = true
		u.Preedit = scene.IMEPreedit{}
		composition = ""
	}
	if !u.Valid() || utf8.RuneCountInString(u.Commit) > 256 {
		return false
	}
	l.draft, l.composition, l.dirty = u, composition, true
	if h.ime.depth == 0 {
		h.flushLimitedLocked()
	}
	return true
}
