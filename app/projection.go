package app

import "github.com/Maxiviper117/voa/signal"

// Projections registers actor-owned selectors during view construction.
type Projections[M any] struct {
	rt        *signal.Runtime
	scope     *signal.Scope
	selectors []func(M) func()
}

func newProjections[M any]() *Projections[M] {
	r := signal.NewRuntime()
	return &Projections[M]{rt: r, scope: r.Scope()}
}

// ReadOnly exposes a selector without exposing the underlying writable signal.
type ReadOnly[T comparable] struct{ value *signal.Signal[T] }

// Get reads a committed value and tracks its use in the current effect.
func (v ReadOnly[T]) Get(r signal.Read) T { return v.value.Get(r) }

// Select subscribes only to changes in the comparable result.
func Select[M any, T comparable](p *Projections[M], pick func(M) T) ReadOnly[T] {
	var zero T
	v := p.scope.State(zero)
	p.selectors = append(p.selectors, func(m M) func() {
		next := pick(m)
		return func() { v.Set(next) }
	})
	return ReadOnly[T]{v}
}

// All fallible selector work precedes Batch. Batch only coalesces notification.
func (p *Projections[M]) stage(m M) func() {
	changes := make([]func(), len(p.selectors))
	for i, pick := range p.selectors {
		changes[i] = pick(m)
	}
	return func() {
		p.rt.Batch(func() {
			for _, set := range changes {
				set()
			}
		})
	}
}
