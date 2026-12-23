package ui

import "github.com/Maxiviper117/voa/signal"

// Read tracks signal dependencies for the current computation.
type Read = signal.Read

// Signal holds mutable reactive state scoped to a view lifetime.
type Signal[T comparable] = signal.Signal[T]

// Derived represents a cached computation over tracked signals.
type Derived[T comparable] = signal.Derived[T]

// Value allows components to read either a signal or a derived value.
type Value[T comparable] = signal.Value[T]

// Runtime keeps UI patch accounting alongside the reactive runtime.
type Runtime struct{ signal.Runtime }

// NewRuntime creates an independent runtime for reactive UI state.
func NewRuntime() *Runtime { return &Runtime{} }

// Scope owns view bindings and their cleanup callbacks.
type Scope struct {
	*signal.Scope
	rt *Runtime
}

// Scope creates a group of bindings that can be disposed together.
func (r *Runtime) Scope() *Scope { return &Scope{Scope: r.Runtime.Scope(), rt: r} }

// LiveText keeps a styled label synchronized with a reactive string until disposal.
func (s *Scope) LiveText(v Value[string], classes string) *Node {
	n := Text("", classes)
	n.Bound = true
	s.Effect(func(r Read) {
		val := v.Get(r)
		if val != n.Label {
			n.Label = val
			s.rt.Patches++
		}
	})
	return n
}

// String formats a value for display using Go's default representation.
func String[T comparable](v T) string { return signal.String(v) }
