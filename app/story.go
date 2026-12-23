package app

import (
	"context"
	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/internal/scene"

	"github.com/Maxiviper117/voa/ui"
)

// Story drives the actual actor transition on one thread without starting
// services or subscriptions. Supply their messages explicitly.
type Story[M, Msg any] struct{ a *actor[M, Msg] }

// NewStory builds an independent initial scene and selector scope.
func NewStory[M, Msg any](p Program[M, Msg]) (*Story[M, Msg], error) {
	a := newActor(context.Background(), p, 1)
	var zero Msg
	if err := a.transition(zero, true, true); err != nil {
		a.close()
		return nil, err
	}
	return &Story[M, Msg]{a}, nil
}

// Close disposes the story's projection scope.
func (s *Story[M, Msg]) Close() { s.a.close() }

// Send delivers one message without synthesizing any follow-up messages.
func (s *Story[M, Msg]) Send(msg Msg) error { return s.a.transition(msg, false, true) }

// Scene returns a detached copy of the most recent committed snapshot.
func (s *Story[M, Msg]) Scene() (ui.Scene, error) { v, _, err := s.a.mail.After(0); return v, err }

// Model returns an isolated snapshot for assertions.
func (s *Story[M, Msg]) Model() M { return s.a.p.Clone(s.a.model) }

// Control dispatches a control event through the mounted story focus scope.
func (s *Story[M, Msg]) Control(input ui.ControlInput) error {
	return s.a.control(transport.Event{Revision: s.a.revision, Control: &scene.ControlFrame{Input: input}}, true)
}
