package behavior

// ValueObservation pairs a change with the target that produced it.
type ValueObservation[T comparable] struct {
	Target string
	Change ValueChange[T]
}
type changeSubscription[T comparable] struct {
	active bool
	target string
	notify func(ValueObservation[T])
}

// ChangeObserver routes changes from named targets to their subscribers.
type ChangeObserver[T comparable] struct{ subscriptions []*changeSubscription[T] }

// NewChangeObserver creates an observer with no attached targets.
func NewChangeObserver[T comparable]() *ChangeObserver[T] { return &ChangeObserver[T]{} }

// Attach forwards changes under target until the returned function is called.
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

// Observe subscribes to one target or, for an empty target, all changes.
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
