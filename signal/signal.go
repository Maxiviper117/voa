// Package signal implements scoped reactive state, derivations, effects and batching.
package signal

import "fmt"

// Runtime coordinates reactive dependency tracking, batching and effect execution.
type Runtime struct {
	depth      int
	evaluating int
	queue      []*observer
	flushing   bool
	Patches    int
}

// NewRuntime creates an independent reactive graph.
func NewRuntime() *Runtime { return &Runtime{} }

// Batch defers effect processing until the outermost batch finishes.
func (r *Runtime) Batch(fn func()) {
	r.depth++
	defer func() {
		r.depth--
		if r.depth == 0 {
			r.Flush()
		}
	}()
	fn()
}

// Flush runs pending effects and processes changes they schedule.
func (r *Runtime) Flush() {
	if r.flushing || r.depth > 0 {
		return
	}
	r.flushing = true
	defer func() { r.flushing = false }()
	for len(r.queue) > 0 {
		o := r.queue[0]
		r.queue = r.queue[1:]
		o.pending = false
		if !o.dead {
			o.run()
		}
	}
}

// Scope owns reactive values, effects and cleanup callbacks for one lifetime.
type Scope struct {
	rt      *Runtime
	cleanup []func()
	dead    bool
}

// Scope creates a lifetime within this runtime.
func (r *Runtime) Scope() *Scope { return &Scope{rt: r} }

// OnDispose registers cleanup to run when the scope is disposed.
func (s *Scope) OnDispose(fn func()) {
	if s.dead {
		fn()
		return
	}
	s.cleanup = append(s.cleanup, fn)
}

// Dispose detaches observers and runs registered cleanup callbacks.
func (s *Scope) Dispose() {
	if s.dead {
		return
	}
	s.dead = true
	for i := len(s.cleanup) - 1; i >= 0; i-- {
		s.cleanup[i]()
	}
	s.cleanup = nil
}
func (s *Scope) ensure() {
	if s.dead {
		panic("scope disposed")
	}
}

type source struct {
	rt   *Runtime
	subs map[*observer]struct{}
}

func (b *source) track(r Read) {
	if r.o == nil {
		return
	}
	if r.o.rt != b.rt || r.o.dead {
		panic("invalid read context")
	}
	if b.subs == nil {
		b.subs = map[*observer]struct{}{}
	}
	b.subs[r.o] = struct{}{}
	r.o.deps[b] = struct{}{}
}
func (b *source) notify() {
	for o := range b.subs {
		o.invalidate()
	}
}

// Read connects a value access to the computation currently collecting dependencies.
type Read struct{ o *observer }
type observer struct {
	rt            *Runtime
	deps          map[*source]struct{}
	dead, pending bool
	invalidate    func()
	run           func()
}

func (o *observer) clear() {
	for b := range o.deps {
		delete(b.subs, o)
	}
	o.deps = map[*source]struct{}{}
}
func (o *observer) dispose() { o.dead = true; o.clear() }
func (s *Scope) observe() *observer {
	s.ensure()
	o := &observer{rt: s.rt, deps: map[*source]struct{}{}}
	s.OnDispose(o.dispose)
	return o
}

// Signal holds mutable state and tracks computations that read it.
type Signal[T comparable] struct {
	request func(T)
	b       source
	value   T
	scope   *Scope
}

// State creates a scoped signal initialized to v.
func (s *Scope) State[T comparable](v T) *Signal[T] {
	s.ensure()
	return &Signal[T]{b: source{rt: s.rt}, value: v, scope: s}
}

// Get subscribes the computation identified by r to future changes.
func (s *Signal[T]) Get(r Read) T { s.scope.ensure(); s.b.track(r); return s.value }

// Peek reads the current value without subscribing to changes.
func (s *Signal[T]) Peek() T { return s.Get(Read{}) }

// Set updates the stored value and notifies dependents when it changes.
func (s *Signal[T]) Set(v T) {
	s.scope.ensure()
	if s.b.rt.evaluating > 0 {
		panic("signal write inside derivation or effect")
	}
	if s.request != nil {
		s.request(v)
		return
	}
	s.publish(v)
}

func (s *Signal[T]) publish(v T) {
	if s.value == v {
		return
	}
	s.value = v
	s.b.notify()
	s.b.rt.Flush()
}

// Update transforms the current value without tracking the read.
func (s *Signal[T]) Update(fn func(T) T) { s.Set(fn(s.Peek())) }

// Effect runs a scoped callback and tracks its reads for subsequent updates.
func (s *Scope) Effect(fn func(Read)) {
	o := s.observe()
	o.run = func() { o.clear(); s.rt.evaluating++; defer func() { s.rt.evaluating-- }(); fn(Read{o}) }
	o.invalidate = func() {
		if !o.pending && !o.dead {
			o.pending = true
			s.rt.queue = append(s.rt.queue, o)
		}
	}
	o.run()
}

// Value provides a dependency-tracked read of a signal or derived value.
type Value[T comparable] interface{ Get(Read) T }

// Format derives display text from a reactive value using f.
func (s *Scope) Format[T comparable](v Value[T], f func(T) string) *Derived[string] {
	return s.Derived(func(r Read) string { return f(v.Get(r)) })
}

// String formats a value with the default Go representation.
func String[T comparable](v T) string { return fmt.Sprint(v) }

// Controlled forwards attempted writes to request. Only the returned
// publisher can change the value observed by readers.
func Controlled[T comparable](scope *Scope, initial T, request func(T)) (*Signal[T], func(T)) {
	if request == nil {
		panic("missing control change handler")
	}
	s := scope.State(initial)
	s.request = request
	return s, func(value T) {
		scope.ensure()
		if s.b.rt.evaluating > 0 {
			panic("publish during evaluation")
		}
		s.publish(value)
	}
}
