package signal

// Derived caches a computation and invalidates it when a dependency changes.
type Derived[T comparable] struct {
	b             source
	o             *observer
	calc          func(Read) T
	value         T
	dirty, active bool
}

// Derived creates a computed value that tracks dependencies accessed through Read.
func (s *Scope) Derived[T comparable](fn func(Read) T) *Derived[T] {
	d := &Derived[T]{b: source{rt: s.rt}, o: s.observe(), calc: fn, dirty: true}
	d.o.invalidate = func() {
		if !d.dirty && !d.o.dead {
			d.dirty = true
			d.b.notify()
		}
	}
	return d
}

// Get tracks the read and recomputes only when a dependency has invalidated the cache.
func (d *Derived[T]) Get(r Read) T {
	if d.o.dead {
		panic("derived scope disposed")
	}
	if d.active {
		panic("reactive dependency cycle")
	}
	d.b.track(r)
	if !d.dirty {
		return d.value
	}
	d.active = true
	d.o.rt.evaluating++
	defer func() { d.active = false; d.o.rt.evaluating-- }()
	d.o.clear()
	d.value = d.calc(Read{d.o})
	d.dirty = false
	return d.value
}

// Peek reads the computed value without subscribing the caller.
func (d *Derived[T]) Peek() T { return d.Get(Read{}) }
