package app

import "github.com/Maxiviper117/voa/signal"

// Projections registers actor-owned selectors during view construction.
type Projections[M any] struct {
	rt            *signal.Runtime
	scope         *signal.Scope
	selectors     []func(M) func()
	resets        []func()
	invalidations uint64
}

func newProjections[M any]() *Projections[M] {
	r := signal.NewRuntime()
	return &Projections[M]{rt: r, scope: r.Scope()}
}

// ReadOnly exposes a selector without exposing the underlying writable signal.
type ReadOnly[T comparable] struct {
	value     *signal.Signal[T]
	candidate **T
}

// Get reads a committed value and tracks its use in the current effect.
func (v ReadOnly[T]) Get(r signal.Read) T { return v.value.Get(r) }

// Select subscribes only to changes in the comparable result.
func Select[M any, T comparable](p *Projections[M], pick func(M) T) ReadOnly[T] {
	var zero T
	v := p.scope.State(zero)
	var candidate *T
	p.resets = append(p.resets, func() { candidate = nil })
	p.selectors = append(p.selectors, func(m M) func() {
		next := pick(m)
		candidate = &next
		return func() {
			if next != v.Peek() {
				p.invalidations++
			}
			v.Set(next)
		}
	})
	return ReadOnly[T]{v, &candidate}
}

// Preview reads the staged value inside View. Ordinary reads remain committed.
func (v ReadOnly[T]) Preview() T {
	if t := *v.candidate; t != nil {
		return *t
	}
	return v.value.Peek()
}

func (p *Projections[M]) clear() {
	for _, reset := range p.resets {
		reset()
	}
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
