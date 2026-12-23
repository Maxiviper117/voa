package app

import (
	"context"
	"testing"
	"time"
)

func TestListenerTerminalGeneration(t *testing.T) {
	for _, failure := range []bool{false, true} {
		s := newScheduler[string](t.Context(), nil, 1)
		defer s.close()
		tree, owner := Tree{}.Mount(Root(), "panel")
		k := slot{owner, "prefs"}
		source := Subscription{Owner: owner, Key: k.key, Kind: "clock"}
		watch := func(context.Context, Subscription, func(string) bool) {
			if failure {
				panic("failed watcher")
			}
		}
		set := func() { s.reconcile(tree, map[slot]Subscription{k: source}, watch) }
		receiveEnd := func() result[string] {
			select {
			case r := <-s.done:
				return r
			case <-time.After(time.Second):
				t.Fatal("missing end")
				return result[string]{}
			}
		}
		set()
		old := receiveEnd()
		source.Payload = "replacement"
		set()
		successor := s.listeners[k].id
		if _, ok := s.accept(old); ok || s.listeners[k].id != successor {
			t.Fatal("old end affected replacement")
		}
		current := receiveEnd()
		if _, ok := s.accept(current); ok != failure || len(s.listeners) != 0 || len(s.watching) != 0 {
			t.Fatal("terminal not retired", current)
		}
		if _, ok := s.accept(current); ok {
			t.Fatal("duplicate end")
		}
		set()
		if s.next != successor {
			t.Fatal("busy restart")
		}
		s.reconcile(tree.Dispose(owner), nil, watch)
		tree, owner = tree.Dispose(owner).Mount(Root(), "panel")
		k.owner = owner
		source.Owner = owner
		set()
		if s.next <= successor {
			t.Fatal("new mount did not start")
		}
		s.accept(receiveEnd())
	}
}

func TestOldWatcherEndAfterRemount(t *testing.T) {
	s := newScheduler[string](t.Context(), nil, 2)
	defer s.close()
	tree, owner := Tree{}.Mount(Root(), "page")
	watch := func(ctx context.Context, sub Subscription, emit func(string) bool) {
		if sub.Payload == "old" {
			panic("old generation")
		}
		emit("live")
		<-ctx.Done()
	}
	mount := func(payload string) {
		k := slot{owner, "events"}
		s.reconcile(tree, map[slot]Subscription{k: {Owner: owner, Key: k.key, Payload: payload}}, watch)
	}
	mount("old")
	deadline := time.Now().Add(time.Second)
	for len(s.done) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(s.done) != 1 {
		t.Fatal("missing old end")
	}
	tree, owner = tree.Dispose(owner).Mount(Root(), "page")
	mount("new")
	old := <-s.done
	if _, ok := s.accept(old); ok || old.fault == nil || len(s.listeners) != 1 {
		t.Fatal("retired fault affected live mount")
	}
	select {
	case item := <-s.done:
		if msg, ok := s.accept(item); !ok || msg != "live" {
			t.Fatal("missing successor")
		}
	case <-time.After(time.Second):
		t.Fatal("successor never ran")
	}
}

func TestWatcherPanicReportedOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	p := fixture()
	faults := make(chan error, 2)
	p.Fault = func(err error) {
		select {
		case faults <- err:
		default:
		}
	}
	p.Subscriptions = func(sample) []Subscription { return []Subscription{{Key: "clock", Kind: "ticker"}} }
	p.Watch = func(context.Context, Subscription, func(string) bool) { panic("failed") }
	a := newActor(ctx, p, 1)
	start, done := make(chan error, 1), make(chan struct{})
	go a.serve(ctx, start, done)
	defer func() { cancel(); <-done }()
	if err := <-start; err != nil {
		t.Fatal(err)
	}
	select {
	case <-faults:
	case <-ctx.Done():
		t.Fatal("watcher panic lost")
	}
	cancel()
	<-done
	if len(faults) != 0 || a.revision != 1 || a.jobs.next != 1 {
		t.Fatal("unexpected restart or model transition")
	}
}
