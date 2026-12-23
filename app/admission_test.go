package app

import (
	"context"
	"strconv"
	"testing"
	"time"

	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

func TestGlobalLimitsAndRetirement(t *testing.T) {
	release := make(chan struct{})
	s := newScheduler(t.Context(), func(context.Context, Request) string { <-release; return "done" }, 1)
	defer s.close()
	defer close(release)
	for i := 0; i < 500; i++ {
		s.issue(Command{Key: "search", Policy: Latest})
		s.pump()
	}
	if len(s.running) != maxWorkers || len(s.waiting) != 1 {
		t.Fatal("cancellation released a physical worker prematurely")
	}
	rejected := 0
	for i := 0; i < 1000; i++ {
		if s.issue(Command{Key: strconv.Itoa(i), Policy: Queue}) != nil {
			rejected++
		}
		s.pump()
	}
	if len(s.running) > maxWorkers || len(s.waiting) != maxCommands || rejected != 1001-maxCommands {
		t.Fatal(len(s.running), len(s.waiting), rejected)
	}
}

func TestNoQueuedStartUntilOwnerCommit(t *testing.T) {
	s := newScheduler(t.Context(), func(context.Context, Request) int { return 1 }, 1)
	defer s.close()
	tree, id := (Tree{}).Mount(Root(), "child")
	s.reconcile(tree, nil, nil)
	for range 2 {
		s.issue(Command{Owner: id, Key: "q", Policy: Queue})
		s.pump()
	}
	s.accept(<-s.done)
	if len(s.active) != 0 {
		t.Fatal("queued work started before commit")
	}
	s.reconcile(tree.Dispose(id), nil, nil)
	s.pump()
	if len(s.running) != 0 || len(s.waiting) != 0 {
		t.Fatal("ran retired work")
	}
}

func TestActorCapacityOne(t *testing.T) {
	for _, kind := range []string{"success", "panic", "invalid"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			blocked, release, worker := make(chan struct{}), make(chan struct{}), make(chan struct{})
			p := fixture()
			p.Initial.Saving = true
			p.Init = []Command{{Kind: "write", Key: "save", Operation: "one", Policy: SingleFlight}}
			p.Service = func(ctx context.Context, r Request) string {
				select {
				case <-ctx.Done():
					return "cancel"
				case <-worker:
				}
				if kind == "panic" {
					panic("lost ack")
				}
				if kind == "invalid" {
					return "bad"
				}
				return "saved"
			}
			p.Failure = func(r Request, why Failure) string { return "unknown" }
			original := p.Feature
			p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
				if msg == "idle" && m.Saving {
					select {
					case <-blocked:
					default:
						close(blocked)
					}
					select {
					case <-ctx.Done():
					case <-release:
					}
				}
				if msg == "unknown" {
					m.Saving = false
					m.Count = 2
					return Next[sample, string, None](m)
				}
				return original.Update(m, msg)
			})
			a := newActor(ctx, p, 1)
			start, done := make(chan error, 1), make(chan struct{})
			go a.serve(ctx, start, done)
			defer func() { cancel(); <-done }()
			if err := <-start; err != nil {
				t.Fatal(err)
			}
			input := transport.Event{Revision: 1, Kind: "idle", Target: ui.KeyRef{Epoch: 1}}
			a.input.Offer(input)
			select {
			case <-blocked:
			case <-ctx.Done():
				t.Fatal("dispatcher never paused")
			}
			if !a.input.Offer(input) || a.input.Offer(input) {
				t.Fatal("expected full input")
			}
			close(worker)
			for len(a.jobs.done) == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			close(release)
			for ctx.Err() == nil {
				if _, ok, _ := a.mail.After(3); ok {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if ctx.Err() != nil {
				t.Fatal("starved completion or rapid click lost")
			}
			cancel()
			<-done
			want := 1
			if kind != "success" {
				want = 2
			}
			if a.model.Saving || a.model.Count != want || a.revision != 4 {
				t.Fatal(a.model, a.revision)
			}
		})
	}
}
