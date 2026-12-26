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

// editLimitedLocked admits native-supplied text and standalone relative deletion
// at the actor's selection, never absolute offsets or speculative selections.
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
	case IMEDelete, IMEDeleteCodePoints:
		// Do not combine an opaque deletion with a commit/compose or another
		// deletion in one batch: their intermediate document is unknown.
		if l.dirty || len(l.pending) >= limitedCapacity || text != "" || a < 0 || b < 0 || a > scene.MaxClipboardBytes || b > scene.MaxClipboardBytes {
			return false
		}
		unit := scene.IMEDeleteUTF16
		if op == IMEDeleteCodePoints {
			unit = scene.IMEDeleteScalars
		}
		l.draft = scene.IMEUpdate{RelativeDelete: scene.IMERelativeDelete{Unit: unit, Before: uint32(a), After: uint32(b)}}
		l.dirty = true
		if h.ime.depth == 0 {
			h.flushLimitedLocked()
		}
		return true
	case IMECompose, IMECommit, IMEFinish:
		if len(l.pending) >= limitedCapacity || l.draft.RelativeDelete.Unit != scene.IMEDeleteNone {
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
