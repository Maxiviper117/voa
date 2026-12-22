package behavior

import (
	"errors"
	"fmt"
)

// InputSource identifies the origin of an action, not an authority to execute it.
type InputSource string

const (
	SourcePointer       InputSource = "pointer"
	SourceTouch         InputSource = "touch"
	SourcePen           InputSource = "pen"
	SourceKeyboard      InputSource = "keyboard"
	SourceCode          InputSource = "code"
	SourceAgent         InputSource = "agent"
	SourceAccessibility InputSource = "accessibility"
	SourceUnknown       InputSource = "unknown"
)

type ChangeDetails struct {
	Source   InputSource
	Reason   string
	canceled bool
}

func (d *ChangeDetails) Cancel()            { d.canceled = true }
func (d ChangeDetails) Canceled() bool      { return d.canceled }
func (d ChangeDetails) KeyboardFocus() bool { return d.Source == SourceKeyboard }
func SourceOf(source InputSource) InputSource {
	switch source {
	case SourcePointer, SourceTouch, SourcePen, SourceKeyboard, SourceCode, SourceAgent, SourceAccessibility:
		return source
	default:
		return SourceUnknown
	}
}
func WithSource(source InputSource, reason string) ChangeDetails {
	return ChangeDetails{Source: SourceOf(source), Reason: reason}
}

type ChangeStatus string

const (
	ChangeUnchanged ChangeStatus = "unchanged"
	ChangeApplied   ChangeStatus = "applied"
	ChangeRequested ChangeStatus = "requested"
	ChangeCanceled  ChangeStatus = "canceled"
)

type ValueChange[T comparable] struct {
	Before, After T
	Details       ChangeDetails
	Status        ChangeStatus
}

// Change models a controlled or uncontrolled value. An accepted controlled
// request never overwrites its authoritative value; Sync is the owner's update.
type Change[T comparable] struct {
	value      T
	controlled bool
	before     func(T, *ChangeDetails)
	observers  []*valueObserver[T]
	busy       bool
}
type valueObserver[T comparable] struct {
	active bool
	fn     func(ValueChange[T])
}

func NewChange[T comparable](initial T, controlled bool, before func(T, *ChangeDetails)) *Change[T] {
	return &Change[T]{value: initial, controlled: controlled, before: before}
}
func (c *Change[T]) Value() T         { return c.value }
func (c *Change[T]) Controlled() bool { return c.controlled }
func (c *Change[T]) Request(next T, details ChangeDetails) ValueChange[T] {
	old := c.value
	v := ValueChange[T]{Before: old, After: old, Details: details, Status: ChangeUnchanged}
	if old == next {
		return v
	}
	if c.busy {
		v.Status = ChangeCanceled
		v.Details.Cancel()
		return v
	}
	c.busy = true
	defer func() { c.busy = false }()
	if c.before != nil {
		c.before(next, &details)
	}
	v.Details = details
	if details.Canceled() {
		v.Status = ChangeCanceled
		return v
	}
	if c.controlled {
		v.After = next
		v.Status = ChangeRequested
		return v
	}
	c.value = next
	v.After = next
	v.Status = ChangeApplied
	c.notify(v)
	return v
}
func (c *Change[T]) Sync(value T, details ChangeDetails) ValueChange[T] {
	old := c.value
	v := ValueChange[T]{Before: old, After: old, Details: details, Status: ChangeUnchanged}
	if old == value {
		return v
	}
	if c.busy {
		v.Status = ChangeCanceled
		v.Details.Cancel()
		return v
	}
	c.busy = true
	defer func() { c.busy = false }()
	c.value = value
	v.After = value
	v.Status = ChangeApplied
	c.notify(v)
	return v
}
func (c *Change[T]) Observe(fn func(ValueChange[T])) func() {
	if fn == nil {
		return func() {}
	}
	o := &valueObserver[T]{active: true, fn: fn}
	c.observers = append(c.observers, o)
	return func() {
		o.active = false
		o.fn = nil
		for i, x := range c.observers {
			if x == o {
				c.observers = append(c.observers[:i], c.observers[i+1:]...)
				break
			}
		}
	}
}
func (c *Change[T]) notify(v ValueChange[T]) {
	for _, o := range append([]*valueObserver[T](nil), c.observers...) {
		if o.active {
			o.fn(v)
		}
	}
}

// Dispatch asks an explicit callback to accept/cancel an action.
// The callback contract is pure decision logic; effects run only after acceptance.
func Dispatch(details ChangeDetails, before func(*ChangeDetails), accepted func()) bool {
	if before != nil {
		before(&details)
	}
	if details.Canceled() {
		return false
	}
	if accepted != nil {
		accepted()
	}
	return true
}

// Commit keeps an interaction's draft separate from the accepted value.
type Commit[T comparable] struct {
	original, draft T
	active          bool
}

func NewCommit[T comparable](initial T) *Commit[T] {
	return &Commit[T]{original: initial, draft: initial}
}
func (c *Commit[T]) Begin(value T)    { c.original = value; c.draft = value; c.active = true }
func (c *Commit[T]) Draft() (T, bool) { return c.draft, c.active }
func (c *Commit[T]) Update(value T) bool {
	if !c.active {
		return false
	}
	c.draft = value
	return true
}
func (c *Commit[T]) Finish(details ChangeDetails, before func(T, *ChangeDetails)) (T, bool) {
	if !c.active {
		return c.original, false
	}
	c.active = false
	if before != nil {
		before(c.draft, &details)
	}
	if details.Canceled() {
		c.draft = c.original
		return c.original, false
	}
	c.original = c.draft
	return c.original, true
}
func (c *Commit[T]) Cancel() T { c.active = false; c.draft = c.original; return c.original }

type UndoStack[T comparable] struct {
	values       []T
	index, limit int
}

func NewUndoStack[T comparable](initial T, limit int) *UndoStack[T] {
	if limit < 1 {
		limit = 1
	}
	return &UndoStack[T]{values: []T{initial}, limit: limit}
}
func (u *UndoStack[T]) Current() T { return u.values[u.index] }
func (u *UndoStack[T]) Record(v T) bool {
	if u.Current() == v {
		return false
	}
	u.values = append(u.values[:u.index+1], v)
	if n := len(u.values) - u.limit; n > 0 {
		u.values = append([]T(nil), u.values[n:]...)
	}
	u.index = len(u.values) - 1
	return true
}
func (u *UndoStack[T]) Undo() (T, bool) {
	if u.index == 0 {
		return u.Current(), false
	}
	u.index--
	return u.Current(), true
}
func (u *UndoStack[T]) Redo() (T, bool) {
	if u.index+1 >= len(u.values) {
		return u.Current(), false
	}
	u.index++
	return u.Current(), true
}

// Controller exposes only application-approved methods while the owner is attached.
// An old detach function cannot detach a replacement attachment.
type Controller[T any] struct {
	value    T
	attached bool
	epoch    uint64
}

func (c *Controller[T]) Attach(value T) func() {
	c.epoch++
	e := c.epoch
	c.value = value
	c.attached = true
	return func() {
		if c.epoch == e {
			var zero T
			c.value = zero
			c.attached = false
		}
	}
}
func (c *Controller[T]) Get() (T, bool) { return c.value, c.attached }

// StageChange is only for reversible, in-memory state values. Effects external
// to the value setter are not rollback-safe. Stage/restore will refuse stale values.
type StageChange[T comparable] struct {
	Read  func() T
	Write func(T)
	Next  T
}
type StagedValues[T comparable] struct {
	changes []StageChange[T]
	prior   []T
	done    bool
}

var ErrStageConflict = errors.New("staged value changed outside transaction")

func StageChanges[T comparable](changes ...StageChange[T]) (*StagedValues[T], error) {
	for i, c := range changes {
		if c.Read == nil || c.Write == nil {
			return nil, fmt.Errorf("stage change %d has no read/write", i)
		}
	}
	s := &StagedValues[T]{changes: append([]StageChange[T](nil), changes...)}
	for _, c := range changes {
		s.prior = append(s.prior, c.Read())
	}
	for _, c := range changes {
		c.Write(c.Next)
	}
	return s, nil
}
func (s *StagedValues[T]) Commit() { s.done = true; s.changes = nil; s.prior = nil }
func (s *StagedValues[T]) Restore() error {
	if s.done {
		return nil
	}
	for _, c := range s.changes {
		if c.Read() != c.Next {
			return ErrStageConflict
		}
	}
	for i := len(s.changes) - 1; i >= 0; i-- {
		s.changes[i].Write(s.prior[i])
	}
	s.Commit()
	return nil
}

// ValueObservation is a normalized change event. ObserveChanges fans these
// into named subscriptions; matching target IDs identify the bound primitive.
type ValueObservation[T comparable] struct {
	Target string
	Change ValueChange[T]
}
type changeSubscription[T comparable] struct {
	active bool
	target string
	notify func(ValueObservation[T])
}
type ChangeObserver[T comparable] struct{ subscriptions []*changeSubscription[T] }

func NewChangeObserver[T comparable]() *ChangeObserver[T] { return &ChangeObserver[T]{} }
func (o *ChangeObserver[T]) Attach(target string, c *Change[T]) func() {
	if c == nil || target == "" {
		return func() {}
	}
	return c.Observe(func(v ValueChange[T]) {
		for _, sub := range append([]*changeSubscription[T](nil), o.subscriptions...) {
			if sub.active && (sub.target == "" || sub.target == target) {
				sub.notify(ValueObservation[T]{target, v})
			}
		}
	})
}
func (o *ChangeObserver[T]) Observe(target string, notify func(ValueObservation[T])) func() {
	if notify == nil {
		return func() {}
	}
	s := &changeSubscription[T]{active: true, target: target, notify: notify}
	o.subscriptions = append(o.subscriptions, s)
	return func() {
		s.active = false
		s.notify = nil
		for i, v := range o.subscriptions {
			if v == s {
				o.subscriptions = append(o.subscriptions[:i], o.subscriptions[i+1:]...)
				break
			}
		}
	}
}

type HistoryRecord[T comparable] struct {
	Target        string
	Before, After T
	Source        InputSource
	Reason        string
}
type ValueHistory[T comparable] struct {
	Records []HistoryRecord[T]
}

func NewHistory[T comparable]() *ValueHistory[T] { return &ValueHistory[T]{} }
func (h *ValueHistory[T]) Record(target string, v ValueChange[T]) bool {
	if target == "" || v.Status != ChangeApplied || v.Before == v.After {
		return false
	}
	h.Records = append(h.Records, HistoryRecord[T]{Target: target, Before: v.Before, After: v.After, Source: v.Details.Source, Reason: v.Details.Reason})
	return true
}

// UndoSource computes the most recent reversible edit by source. It refuses to
// rewind a target that was subsequently changed, even if its value happens to
// equal the recorded after value. Read/write must be pure state bindings.
func (h *ValueHistory[T]) UndoSource(source InputSource, read func(string) (T, bool), write func(string, T) bool) (HistoryRecord[T], bool) {
	if read == nil || write == nil {
		return HistoryRecord[T]{}, false
	}
	for i := len(h.Records) - 1; i >= 0; i-- {
		rec := h.Records[i]
		if rec.Source != source {
			continue
		}
		for _, later := range h.Records[i+1:] {
			if later.Target == rec.Target {
				return HistoryRecord[T]{}, false
			}
		}
		cur, ok := read(rec.Target)
		if !ok || cur != rec.After || !write(rec.Target, rec.Before) {
			return HistoryRecord[T]{}, false
		}
		h.Records = append(h.Records[:i], h.Records[i+1:]...)
		return rec, true
	}
	return HistoryRecord[T]{}, false
}
