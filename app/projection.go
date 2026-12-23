package app

import "github.com/Maxiviper117/voa/signal"

// Projections registers actor-owned selectors during view construction.
type Projections[M any] struct {
	rt                                  *signal.Runtime
	scope                               *signal.Scope
	selectors                           []func(M) func()
	resets                              []func()
	invalidations, evaluations, patches uint64
	labels                              map[string]ReadOnly[string]
	structural                          bool
}

func newProjections[M any]() *Projections[M] {
	r := signal.NewRuntime()
	return &Projections[M]{rt: r, scope: r.Scope()}
}

// Select subscribes only to changes in the comparable result.
func Select[M any, T comparable](p *Projections[M], pick func(M) T) ReadOnly[T] {
	return selectValue(p, pick, true)
}
func selectValue[M any, T comparable](p *Projections[M], pick func(M) T, structural bool) ReadOnly[T] {
	var zero T
	v := p.scope.State(zero)
	var candidate *T
	p.resets = append(p.resets, func() { candidate = nil })
	p.selectors = append(p.selectors, func(m M) func() {
		next := pick(m)
		candidate = &next
		if structural && next != v.Peek() {
			p.structural = true
		}
		return func() {
			if next != v.Peek() {
				p.invalidations++
			}
			v.Set(next)
		}
	})
	return ReadOnly[T]{v, &candidate}
}

func (p *Projections[M]) clear() {
	for _, reset := range p.resets {
		reset()
	}
}

// All fallible selector work precedes Batch. Batch only coalesces notification.
func (p *Projections[M]) stage(m M) func() {
	p.structural = false
	changes := make([]func(), len(p.selectors))
	for i, pick := range p.selectors {
		p.evaluations++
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
