package app

import (
	"context"
	"testing"
	"time"

	transport "github.com/Maxiviper117/voa/internal/runtime"
	"github.com/Maxiviper117/voa/ui"
)

type sample struct {
	Saving bool
	Count  int
}
type transition = Step[sample, string, None]

func fixture() Program[sample, string] {
	return Program[sample, string]{
		Failure: func(Request, Failure) string { return "failed" }, Window: Window{Width: 400, Height: 300},
		Clone: func(m sample) sample { return m },
		Feature: Reduce[sample, string, None](func(m sample, msg string) transition {
			switch msg {
			case "bad":
				m.Count = -1
			case "saved":
				m.Saving = false
				m.Count++
			}
			return Next[sample, string, None](m)
		}),
		View: func(v *View[string], m sample) *ui.Node {
			if m.Count < 0 {
				panic("failed view")
			}
			return v.Action("idle", ui.Button("wait", "", nil), "idle")
		},
	}
}
func TestCommitFaultAndReplay(t *testing.T) {
	p := fixture()
	called := make(chan uint64, 2)
	var a *actor[sample, string]
	p.Service = func(ctx context.Context, r Request) string {
		s, _, _ := a.mail.After(0)
		called <- s.Revision
		return "saved"
	}
	p.Init = []Command{{Key: "save", Kind: "write", Operation: "op1", Policy: SingleFlight}}
	a = newActor(t.Context(), p, 1)
	defer a.close()
	if err := a.transition("", true, false); err != nil {
		t.Fatal(err)
	}
	if rev := <-called; rev != 1 {
		t.Fatal(rev)
	}
	if err := a.transition("bad", false, false); err == nil {
		t.Fatal("missing fault")
	}
	s, _, _ := a.mail.After(0)
	if s.Revision != 1 || a.model.Count != 0 {
		t.Fatal("partial commit")
	}
	preview := newActor(t.Context(), p, 1)
	defer preview.close()
	if err := preview.transition("", true, true); err != nil {
		t.Fatal(err)
	}
	if preview.jobs.next != 0 {
		t.Fatal("replay started I/O")
	}
}

func TestCapacityOneSave(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	p := fixture()
	p.Initial.Saving = true
	release := make(chan struct{})
	p.Service = func(ctx context.Context, r Request) string { <-release; return "saved" }
	p.Init = []Command{{Key: "save", Kind: "save", Policy: SingleFlight}}
	a := newActor(ctx, p, 1)
	defer a.close()
	if err := a.transition("", true, false); err != nil {
		t.Fatal(err)
	}
	if !a.input.Offer(transport.Event{Revision: 1, Kind: "idle", Target: ui.KeyRef{Epoch: 1}}) || a.input.Offer(transport.Event{}) {
		t.Fatal("input capacity")
	}
	close(release)
	var r result[string]
	select {
	case r = <-a.jobs.done:
	case <-ctx.Done():
		t.Fatal("save blocked by native input")
	}
	a.jobs.done <- r
	for i := 0; i < 2; i++ {
		e, out, completion, ok := receive(ctx, a.input.Events(), a.jobs.done, i == 1)
		if !ok || completion != (i == 1) {
			t.Fatal("arbitration")
		}
		if completion {
			msg, ok := a.jobs.accept(out)
			if !ok || a.transition(msg, false, false) != nil {
				t.Fatal("missing save")
			}
		} else if _, ok := a.resolve(e); !ok {
			t.Fatal("missing input")
		}
	}
	if _, ok := a.jobs.accept(r); ok || a.model.Saving || a.model.Count != 1 {
		t.Fatal("terminal result was not one-shot")
	}
}

func TestBlockedProducerShutdown(t *testing.T) {
	ready := make(chan struct{})
	s := newScheduler(t.Context(), func(context.Context, Request) string { close(ready); return "saved" }, 1)
	s.done <- result[string]{id: 99}
	s.issue(Command{Key: "save", Policy: SingleFlight})
	s.pump()
	<-ready
	closed := make(chan struct{})
	go func() { s.close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("worker leaked")
	}
	if _, ok := s.accept(result[string]{id: 1}); ok {
		t.Fatal("late publish")
	}
}

func TestFairUnderSustainedInput(t *testing.T) {
	in := make(chan transport.Event, 1)
	done := make(chan result[string], 1)
	in <- transport.Event{}
	done <- result[string]{}
	for i := 0; i < 100; i++ {
		_, _, c, _ := receive(t.Context(), in, done, i%2 == 1)
		if c != (i%2 == 1) {
			t.Fatal(i)
		}
		if c {
			done <- result[string]{}
		} else {
			in <- transport.Event{}
		}
	}
}

func TestLatestABA(t *testing.T) {
	s := newScheduler(t.Context(), func(ctx context.Context, r Request) string { v, _ := Input[string](r); return v }, 3)
	defer s.close()
	for _, q := range []string{"A", "B", "A"} {
		s.issue(WithInput(Command{Key: "search", Policy: Latest}, q))
		s.pump()
	}
	for id := uint64(1); id <= 3; id++ {
		if _, ok := s.accept(result[string]{id: id}); ok != (id == 3) {
			t.Fatal(id)
		}
	}
}
