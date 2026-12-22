package ui

import "fmt"

type Runtime struct {
	depth      int
	evaluating int
	queue      []*observer
	flushing   bool
	Patches    int
}

func NewRuntime() *Runtime { return &Runtime{} }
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

type Scope struct {
	rt      *Runtime
	cleanup []func()
	dead    bool
}

func (r *Runtime) Scope() *Scope { return &Scope{rt: r} }
func (s *Scope) OnDispose(fn func()) {
	if s.dead {
		fn()
		return
	}
	s.cleanup = append(s.cleanup, fn)
}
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

type Signal[T comparable] struct {
	b     source
	value T
	scope *Scope
}

func (s *Scope) State[T comparable](v T) *Signal[T] {
	s.ensure()
	return &Signal[T]{b: source{rt: s.rt}, value: v, scope: s}
}
func (s *Signal[T]) Get(r Read) T { s.scope.ensure(); s.b.track(r); return s.value }
func (s *Signal[T]) Peek() T      { return s.Get(Read{}) }
func (s *Signal[T]) Set(v T) {
	s.scope.ensure()
	if s.b.rt.evaluating > 0 {
		panic("signal write inside derivation or effect")
	}
	if s.value == v {
		return
	}
	s.value = v
	s.b.notify()
	s.b.rt.Flush()
}
func (s *Signal[T]) Update(fn func(T) T) { s.Set(fn(s.Peek())) }

type Derived[T comparable] struct {
	b             source
	o             *observer
	calc          func(Read) T
	value         T
	dirty, active bool
}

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
func (d *Derived[T]) Peek() T { return d.Get(Read{}) }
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

type Value[T comparable] interface{ Get(Read) T }

func (s *Scope) LiveText(v Value[string], classes string) *Node {
	n := Text("", classes)
	n.bound = true
	s.Effect(func(r Read) {
		val := v.Get(r)
		if val != n.Label {
			n.Label = val
			s.rt.Patches++
		}
	})
	return n
}
func (s *Scope) Format[T comparable](v Value[T], f func(T) string) *Derived[string] {
	return s.Derived(func(r Read) string { return f(v.Get(r)) })
}
func String[T comparable](v T) string { return fmt.Sprint(v) }
