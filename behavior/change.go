package behavior

// InputSource identifies the origin of an action, not an authority to execute it.
type InputSource string

// Input sources describe how a change began, including programmatic and accessibility actions.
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

// ChangeDetails carries the origin, reason and cancellation state of a proposed change.
type ChangeDetails struct {
	Source   InputSource
	Reason   string
	canceled bool
}

// Cancel vetoes the proposed change.
func (d *ChangeDetails) Cancel() { d.canceled = true }

// Canceled reports whether a handler vetoed the proposal.
func (d ChangeDetails) Canceled() bool { return d.canceled }

// KeyboardFocus reports whether the change originated from the keyboard.
func (d ChangeDetails) KeyboardFocus() bool { return d.Source == SourceKeyboard }

// SourceOf maps unrecognized input sources to SourceUnknown.
func SourceOf(source InputSource) InputSource {
	switch source {
	case SourcePointer, SourceTouch, SourcePen, SourceKeyboard, SourceCode, SourceAgent, SourceAccessibility:
		return source
	default:
		return SourceUnknown
	}
}

// WithSource builds change metadata from an input source and reason.
func WithSource(source InputSource, reason string) ChangeDetails {
	return ChangeDetails{Source: SourceOf(source), Reason: reason}
}

// ChangeStatus describes the result of submitting a value.
type ChangeStatus string

// Change outcomes distinguish a local update from a request to a controlled owner.
const (
	ChangeUnchanged ChangeStatus = "unchanged"
	ChangeApplied   ChangeStatus = "applied"
	ChangeRequested ChangeStatus = "requested"
	ChangeCanceled  ChangeStatus = "canceled"
)

// ValueChange pairs the previous and next values with the cause of the transition.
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

// NewChange sets up a controlled or local value with an optional pre-change hook.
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

// NewCommit creates a draft editor starting at initial.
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
