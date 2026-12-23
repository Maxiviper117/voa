package app

import "github.com/Maxiviper117/voa/signal"

// ReadOnly exposes a selector without exposing the underlying writable signal.
type ReadOnly[T comparable] struct {
	value     *signal.Signal[T]
	candidate **T
}

// Get reads a committed value and tracks its use in the current effect.
func (v ReadOnly[T]) Get(r signal.Read) T { return v.value.Get(r) }

// Preview reads the staged value inside View. Ordinary reads remain committed.
func (v ReadOnly[T]) Preview() T {
	if t := *v.candidate; t != nil {
		return *t
	}
	return v.value.Peek()
}
