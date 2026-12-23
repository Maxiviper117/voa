package ui

import "github.com/Maxiviper117/voa/signal"

type Read = signal.Read
type Signal[T comparable] = signal.Signal[T]
type Derived[T comparable] = signal.Derived[T]
type Value[T comparable] = signal.Value[T]

// Runtime keeps UI patch accounting alongside the reactive runtime.
type Runtime struct{ signal.Runtime }

func NewRuntime() *Runtime { return &Runtime{} }

type Scope struct {
	*signal.Scope
	rt *Runtime
}

func (r *Runtime) Scope() *Scope { return &Scope{Scope: r.Runtime.Scope(), rt: r} }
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
func String[T comparable](v T) string { return signal.String(v) }
