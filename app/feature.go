// Package app runs typed state transitions on one actor. Views receive snapshots,
// and services receive command descriptors only after a successful commit.
package app

import (
	"context"
	"slices"
)

// Policy controls concurrent work within one feature and key.
type Policy uint8

const (
	// Latest supersedes previous reads, including identical queries.
	Latest Policy = iota
	// SingleFlight admits at most one active request for a key.
	SingleFlight
	// Queue runs requests in issue order.
	Queue
	// Parallel bounds simultaneous workers by Command.Limit.
	Parallel
)

// Command describes work. Operation identifies a durable service operation
// independently of the runtime request number. Latest is for reads only.
type Command struct {
	Owner                Mount
	Key, Kind, Operation string
	input                any
	Policy               Policy
	Limit                int
}

// WithInput attaches an immutable value to a descriptor. Use a distinct
// Go type for each operation so services need no string parsing or tags.
func WithInput[T any](cmd Command, value T) Command { cmd.input = value; return cmd }

// Input extracts a typed service argument. A mismatched type returns false.
func Input[T any](r Request) (T, bool) { v, ok := r.input.(T); return v, ok }

// Request identifies one invocation, including retries of the same operation.
type Request struct {
	Parent Mount
	Command
	ID uint64
}

// Service interprets descriptors. It must respect cancellation and return
// exactly one terminal message, including for errors and ambiguous writes.
type Service[Msg any] func(context.Context, Request) Msg

// Step describes a transition. Treat models and outputs as immutable values.
// Use value types or copy reference fields before changing them.
type Step[M, Msg, Out any] struct {
	model          M
	commands       []Command
	outputs        []Out
	source, parent Mount
	facts          []fact[Msg]
}

// Next constructs a transition without starting work.
func Next[M, Msg, Out any](model M) Step[M, Msg, Out] { return Step[M, Msg, Out]{model: model} }

// Issue appends descriptors without modifying the original step.
func (s Step[M, Msg, Out]) Issue(commands ...Command) Step[M, Msg, Out] {
	s.commands = append(slices.Clip(s.commands), commands...)
	return s
}

// Emit records public facts for the owning parent after commit.
func (s Step[M, Msg, Out]) Emit(outputs ...Out) Step[M, Msg, Out] {
	s.outputs = append(slices.Clip(s.outputs), outputs...)
	return s
}

// Model returns the immutable model resulting from this transition.
func (s Step[M, Msg, Out]) Model() M { return s.model }

// Commands returns an independent slice of work descriptors.
func (s Step[M, Msg, Out]) Commands() []Command { return slices.Clone(s.commands) }

// Outputs returns the public facts in emission order.
func (s Step[M, Msg, Out]) Outputs() []Out { return slices.Clone(s.outputs) }

// Feature is the same reducer contract at the root and at child boundaries.
type Feature[M, Msg, Out any] interface {
	Update(M, Msg) Step[M, Msg, Out]
}
