package imeowner

import (
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/internal/textdoc"
)

// Receipt describes how the presented actor snapshot reconciled a native batch.
type Receipt uint8

const (
	// Ignored is an old or duplicate presentation.
	Ignored Receipt = iota
	// Opened starts a new native context (restart synchronous native input).
	Opened
	// Acknowledged confirms exactly the sent transaction, retaining queued edits.
	Acknowledged
	// Reset discards unacknowledged shadow edits and requires native restart.
	Reset
	// Closed retires the native context.
	Closed
)

type pending struct {
	serial, revision uint64
	expected         state
	blind            bool
	dispatched       bool
}

// View is the native synchronous projected document. Selection and mark
// indices count UTF-16 units and preserve selection direction.
type View struct {
	Text               string
	Cursor, Anchor     int
	Marked             bool
	MarkStart, MarkEnd int
}

// Owner is confined to the native input owner thread (or its serialized
// callback lane). Only the actor can commit a model. One batch is in flight;
// subsequent native calls may update local query state before its receipt.
type Owner struct {
	focus           scene.IMEFocus
	base, current   state
	full, dirty     bool
	depth           int
	serial, retired uint64
	inflight        *pending
	blind           *scene.IMEUpdate
}

func clone(f scene.IMEFocus) scene.IMEFocus {
	if f.Surrounding != nil {
		v := *f.Surrounding
		f.Surrounding = &v
	}
	if f.Preedit != nil {
		v := *f.Preedit
		f.Preedit = &v
	}
	return f
}
func (o *Owner) adopt(f scene.IMEFocus) {
	s, ok := fromFocus(f)
	retired := max(o.retired, o.focus.Generation)
	serial := f.AcceptedSerial
	if o.focus.Generation == f.Generation {
		serial = max(serial, o.serial)
	}
	*o = Owner{focus: clone(f), base: s, current: s, full: ok, serial: serial, retired: retired}
}
func equalContext(a, b scene.IMEFocus) bool {
	if a.Session != b.Session || a.Generation != b.Generation || a.Revision != b.Revision || a.AcceptedSerial != b.AcceptedSerial {
		return false
	}
	if (a.Surrounding == nil) != (b.Surrounding == nil) || (a.Preedit == nil) != (b.Preedit == nil) {
		return false
	}
	return (a.Surrounding == nil || *a.Surrounding == *b.Surrounding) && (a.Preedit == nil || *a.Preedit == *b.Preedit)
}

// Present reconciles a genuinely presented editor snapshot. Geometry-only
// republication is harmless, stale receipts are ignored and a mismatch
// discards all queued speculative state. The owner must restart native input
// when Reset/Closed is returned, not replay an unconfirmed edit.
func (o *Owner) Present(f scene.IMEFocus) Receipt {
	if f.Generation == 0 {
		if o.focus.Generation == 0 {
			return Ignored
		}
		o.adopt(scene.IMEFocus{})
		return Closed
	}
	if f.Generation < o.focus.Generation || (o.focus.Generation == 0 && f.Generation <= o.retired) {
		return Ignored
	}
	if f.Session == 0 || f.Revision == 0 {
		old := o.focus.Generation
		o.adopt(scene.IMEFocus{})
		o.retired = max(o.retired, f.Generation, old)
		return Reset
	}
	if o.focus.Generation == 0 {
		o.adopt(f)
		return Opened
	}
	if f.Generation == o.focus.Generation && f.Session != o.focus.Session {
		o.adopt(scene.IMEFocus{})
		return Reset
	}
	if f.Generation != o.focus.Generation {
		o.adopt(f)
		return Reset
	}
	if f.Revision < o.focus.Revision {
		return Ignored
	}
	if f.Revision == o.focus.Revision {
		if equalContext(f, o.focus) {
			o.focus.Caret = f.Caret
			return Ignored
		}
		// An inconsistent snapshot with the same identity is not a new
		// context that we can safely edit. Require a new generation.
		o.adopt(scene.IMEFocus{})
		return Reset
	}
	if q := o.inflight; q != nil && f.Revision == q.revision && f.AcceptedSerial == q.serial {
		got, ok := fromFocus(f)
		if (q.blind && !ok && f.Preedit == nil && sameBlindMode(o.focus, f)) || (!q.blind && ok && got == q.expected) {
			o.focus = clone(f)
			o.base = q.expected
			o.inflight = nil
			return Acknowledged
		}
	}
	o.adopt(f)
	return Reset
}

// Query returns the synchronous speculative view only when the complete
// committed document was explicitly offered. A private or cropped context
// is not fabricated as an empty document.
func (o *Owner) Query() (View, bool) {
	if !o.full {
		return View{}, false
	}
	s := o.current
	p := s.projected()
	c, ok := textdoc.ByteToUTF16(p, s.vc)
	a, good := textdoc.ByteToUTF16(p, s.va)
	if !ok || !good {
		return View{}, false
	}
	v := View{Text: p, Cursor: c, Anchor: a, Marked: s.marked}
	if s.marked {
		x, y := s.visualMark()
		v.MarkStart, _ = textdoc.ByteToUTF16(p, x)
		v.MarkEnd, _ = textdoc.ByteToUTF16(p, y)
	}
	return v, true
}

// TextBeforeCursor returns at most units valid UTF-16 units before the
// start of selection. It never returns a partial surrogate.
func (o *Owner) TextBeforeCursor(units int) (string, bool) {
	if !o.full || units < 0 {
		return "", false
	}
	s := o.current
	p := s.projected()
	end := min(s.vc, s.va)
	n, _ := textdoc.ByteToUTF16(p, end)
	i := n - min(n, units)
	start, ok := textdoc.UTF16ToByte(p, i)
	if !ok {
		start, ok = textdoc.UTF16ToByte(p, i+1)
	}
	if !ok {
		return "", false
	}
	return p[start:end], true
}

// TextAfterCursor returns at most units valid UTF-16 units after the end of
// selection and never splits a surrogate.
func (o *Owner) TextAfterCursor(units int) (string, bool) {
	if !o.full || units < 0 {
		return "", false
	}
	s := o.current
	p := s.projected()
	start := max(s.vc, s.va)
	n, _ := textdoc.ByteToUTF16(p, start)
	total, _ := textdoc.UTF16Length(p)
	i := n + min(total-n, units)
	end, ok := textdoc.UTF16ToByte(p, i)
	if !ok {
		end, ok = textdoc.UTF16ToByte(p, i-1)
	}
	if !ok {
		return "", false
	}
	return p[start:end], true
}

// SelectedText returns the current native projected selection.
func (o *Owner) SelectedText() (string, bool) {
	if !o.full {
		return "", false
	}
	s := o.current
	p := s.projected()
	return p[min(s.vc, s.va):max(s.vc, s.va)], true
}

// TextRange reads an exact UTF-16 range in the full projected document.
func (o *Owner) TextRange(start, length int) (string, bool) {
	if !o.full {
		return "", false
	}
	p := o.current.projected()
	a, b, ok := textdoc.UTF16Range(p, start, length)
	if !ok {
		return "", false
	}
	return p[a:b], true
}

// Context returns only the immutable offered surrounding window, including
// its origin when cropped. It is never a fabricated full native document.
func (o *Owner) Context() (scene.IMESurrounding, bool) {
	if o.focus.Surrounding == nil {
		return scene.IMESurrounding{}, false
	}
	c := *o.focus.Surrounding
	n, ok := textdoc.UTF16Length(c.Text)
	if _, _, good := c.UTF16Selection(); !ok || !good || c.OriginUTF16 < 0 || c.TotalUTF16 < c.OriginUTF16 || n > c.TotalUTF16-c.OriginUTF16 ||
		(!c.Cropped && (c.OriginUTF16 != 0 || c.TotalUTF16 != n)) {
		return scene.IMESurrounding{}, false
	}
	return c, true
}

// BeginBatch opens a nested native edit batch. The outer completion must
// precede taking a transport update. The shadow is immediately queryable.
func (o *Owner) BeginBatch() bool {
	if o.focus.Generation == 0 || o.depth == 32 {
		return false
	}
	o.depth++
	return true
}

// EndBatch closes one nested batch, without publishing a model itself.
func (o *Owner) EndBatch() bool {
	if o.depth == 0 {
		return false
	}
	o.depth--
	return true
}

func (o *Owner) mutate(fn func(*state) bool) bool {
	if !o.full {
		return false
	}
	candidate := o.current
	if !fn(&candidate) {
		return false
	}
	o.current = candidate
	o.dirty = true
	return true
}

// SetSelection addresses UTF-16 positions in the current projected document,
// not the stale presented committed value.
func (o *Owner) SetSelection(cursor, anchor int) bool {
	return o.mutate(func(s *state) bool {
		p := s.projected()
		c, ok := textdoc.UTF16ToByte(p, cursor)
		a, good := textdoc.UTF16ToByte(p, anchor)
		if !ok || !good {
			return false
		}
		s.selectBytes(c, a)
		return true
	})
}

// SetComposingRegion marks an exact existing native range without moving
// selection. The ordering of Android's two endpoint arguments is immaterial.
func (o *Owner) SetComposingRegion(start, end int) bool {
	return o.mutate(func(s *state) bool {
		p := s.projected()
		a, ok := textdoc.UTF16ToByte(p, min(start, end))
		b, good := textdoc.UTF16ToByte(p, max(start, end))
		return ok && good && s.markBytes(a, b)
	})
}

// SetComposingText replaces the current composing region or selection,
// remains ephemeral, and honors Android's relative UTF-16 cursor convention.
func (o *Owner) SetComposingText(text string, newCursorPosition int) bool {
	return o.mutate(func(s *state) bool { return s.compose(text, newCursorPosition) })
}

// CommitText completes the current mark or selection, possibly with an
// explicit empty replacement. The candidate remains native-local until sent.
func (o *Owner) CommitText(text string, newCursorPosition int) bool {
	return o.mutate(func(s *state) bool { return s.commit(text, newCursorPosition) })
}

// FinishComposingText ends composition without changing visible text.
func (o *Owner) FinishComposingText() bool {
	return o.mutate(func(s *state) bool {
		old := s.text
		s.materialize()
		return old == s.text || validCommitted(s.text)
	})
}

// DeleteSurroundingText uses native UTF-16 counts (or scalar counts) outside
// the selection/composing union. A split surrogate rejects the entire edit.
func (o *Owner) DeleteSurroundingText(before, after int, codePoints bool) bool {
	return o.mutate(func(s *state) bool { return s.delete(before, after, codePoints) })
}

// SetMarkedText normalizes Cocoa's optional replacement range and its
// composing-relative selection. A nil replacement retains the current mark
// or selection. All offsets are exact UTF-16 code units.
func (o *Owner) SetMarkedText(text string, replacement *[2]int, selectedStart, selectedLength int) bool {
	return o.mutate(func(s *state) bool {
		if replacement != nil {
			a, b, ok := textdoc.UTF16Range(s.projected(), replacement[0], replacement[1])
			if !ok {
				return false
			}
			if a == b {
				s.materialize()
				if !validCommitted(s.text) {
					return false
				}
				s.selectBytes(a, b)
			} else if !s.markBytes(a, b) {
				return false
			}
		}
		a, b, ok := textdoc.UTF16Range(text, selectedStart, selectedLength)
		if !ok || !s.compose(text, 1) {
			return false
		}
		s.selectBytes(s.lo+b, s.lo+a)
		return true
	})
}

// InsertText normalizes Cocoa's explicit replacement and places the caret
// after the inserted text, rather than expanding an unrelated selection.
func (o *Owner) InsertText(text string, replacement *[2]int) bool {
	return o.mutate(func(s *state) bool {
		if replacement != nil {
			a, b, ok := textdoc.UTF16Range(s.projected(), replacement[0], replacement[1])
			if !ok {
				return false
			}
			if a == b {
				s.materialize()
				if !validCommitted(s.text) {
					return false
				}
				s.selectBytes(a, b)
			} else if !s.markBytes(a, b) {
				return false
			}
		}
		return s.commit(text, 1)
	})
}

// Blind reports whether the actor offered a valid editor without a complete
// query document. Cropped context is deliberately not used as a full document.
func (o *Owner) Blind() bool {
	return o.Active() && blindContext(o.focus)
}

func blindContext(f scene.IMEFocus) bool {
	if f.Surrounding == nil {
		return true
	}
	if !f.Surrounding.Cropped {
		return false
	}
	_, ok := (&Owner{focus: f}).Context()
	return ok
}

func sameBlindMode(a, b scene.IMEFocus) bool {
	return (a.Surrounding == nil) == (b.Surrounding == nil) && blindContext(a) && blindContext(b)
}

// QueuePrivate admits a single non-range native batch in a private editor.
// No native query is synthesized and range/selection/deletion operations
// requiring context are rejected. The input owner retains its own simple
// composing payload if needed. Cropped contexts are also blind; a change
// in disclosure mode requires a fresh native connection.
func (o *Owner) QueuePrivate(u scene.IMEUpdate) bool {
	if !o.Blind() || o.inflight != nil || o.blind != nil ||
		u.Replace.Present || u.Mark.Present || u.Selection.Present || u.VisualSelection.Present ||
		u.ExplicitEmptyPreedit || u.DeleteBefore != 0 || u.DeleteAfter != 0 {
		return false
	}
	u.ContextRevision = o.focus.Revision
	if !u.Valid() {
		return false
	}
	if u.CommitCaret != nil {
		c := *u.CommitCaret
		u.CommitCaret = &c
	}
	o.blind = &u
	return true
}

// TakeUpdate emits exactly one ordered actor transaction after the outer
// batch ends. Native queries remain local while awaiting exact presentation.
func (o *Owner) TakeUpdate() (scene.ControlInput, bool) {
	if o.focus.Generation == 0 || o.depth != 0 || o.inflight != nil || (!o.dirty && o.blind == nil) {
		return scene.ControlInput{}, false
	}
	if o.serial == ^uint64(0) || o.focus.Revision == ^uint64(0) {
		return scene.ControlInput{}, false
	}
	var u scene.IMEUpdate
	blind := o.blind != nil
	if blind {
		u = *o.blind
	} else {
		u = o.current.update(o.base, o.focus.Revision)
	}
	if !u.Valid() {
		return scene.ControlInput{}, false
	}
	o.serial++
	o.inflight = &pending{serial: o.serial, revision: o.focus.Revision + 1, expected: o.current, blind: blind}
	o.dirty = false
	o.blind = nil
	return scene.ControlInput{Kind: scene.IMEUpdateKind, IMEGeneration: o.focus.Generation, IMESerial: o.serial, IMEUpdate: u}, true
}

// MarkDispatched records that the native event has been removed from the
// owner FIFO for actor delivery. Merely taking an update is not delivery.
func (o *Owner) MarkDispatched(generation, serial uint64) bool {
	if o.inflight == nil || o.focus.Generation != generation || o.inflight.serial != serial || o.inflight.dispatched {
		return false
	}
	o.inflight.dispatched = true
	return true
}

// ResumeAfterBarrier is called only when the app's tracked control receipt
// and presented-frame barrier have both completed. If a dispatched batch is
// still pending, no exact accepted receipt arrived. Drop the unconfirmed
// candidate and queued changes; never resend it. A native restart is needed.
// An event not yet dequeued from the native FIFO is not rejected here.
func (o *Owner) ResumeAfterBarrier(generation, serial uint64) Receipt {
	if o.inflight == nil || o.focus.Generation != generation || o.inflight.serial != serial || !o.inflight.dispatched {
		return Ignored
	}
	o.current = o.base
	o.dirty = false
	o.depth = 0
	o.inflight = nil
	o.blind = nil
	return Reset
}

// Active reports whether a valid native editor generation is open.
func (o *Owner) Active() bool { return o.focus.Generation != 0 }
