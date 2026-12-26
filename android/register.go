// Package android connects a typed Voa application to the native Android host.
// Register a program factory in init in the application's main package, then
// package it using cmd/voa-android. Each Activity owns a separate app session.
package android

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/androidhost"
)

type runner func(context.Context, nativehost.Window, nativehost.Painter, func(error)) error

type registry struct {
	mu  sync.Mutex
	run runner
}

func (r *registry) set(run runner) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run == nil {
		return errors.New("nil Android program factory")
	}
	if r.run != nil {
		return errors.New("Android program already registered")
	}
	r.run = run
	return nil
}

func (r *registry) get() runner {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.run
}

type session struct {
	host     *androidhost.Host
	run      runner
	started  atomic.Bool
	fontWire []byte
}

func (r *registry) session(refresh int) *session {
	run := r.get()
	if run == nil {
		return nil
	}
	return &session{host: androidhost.New(refresh), run: run}
}

func (s *session) begin() bool { return s.started.CompareAndSwap(false, true) }

var programs registry

// Register registers exactly one typed program factory per process. Call it in
// main.init (not main.main, which is not called by a Go c-shared APK). The
// factory runs once per Activity on the native owner thread and must return a
// fresh Program. Registration is also available on desktop for host tests.
func Register[M, Msg any](factory func() app.Program[M, Msg]) error {
	return register(&programs, factory)
}

func register[M, Msg any](r *registry, factory func() app.Program[M, Msg]) error {
	if factory == nil {
		return errors.New("nil Android program factory")
	}
	return r.set(func(ctx context.Context, w nativehost.Window, painter nativehost.Painter, fault func(error)) error {
		// A panic before RunHosted takes ownership must still close resources.
		p, err := makeProgram(factory)
		if err != nil {
			painter.Close()
			w.Close()
			return err
		}
		if p.Fault == nil {
			p.Fault = fault
		}
		return app.RunHosted(ctx, p, w, painter)
	})
}

func makeProgram[M, Msg any](factory func() app.Program[M, Msg]) (p app.Program[M, Msg], err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("Android program factory panicked")
		}
	}()
	return factory(), nil
}
