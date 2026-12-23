package app

import (
	"context"
	"testing"
	"time"
)

func TestAncestryAndCommittedFacts(t *testing.T) {
	tree, p := (Tree{}).Mount(Root(), "parent")
	tree, other := tree.Mount(Root(), "other")
	tree, c := tree.Mount(p, "detail")
	tree, sibling := tree.Mount(other, "detail")
	tree, reordered := tree.Mount(p, "detail")
	if c != reordered || sibling == c {
		t.Fatal("bad identity")
	}
	feature := func(prop int) Feature[int, int, int] {
		return Reduce[int, int, int](func(m, msg int) Step[int, int, int] { return Next[int, int, int](m + msg).Emit(msg + prop) })
	}
	child := Child[int, int]{c, 3, 1}
	for _, e := range []Addressed[int]{{other, c, 4}, {p, sibling, 4}, {other, sibling, 4}} {
		if _, ok := Route(tree, p, child, e, feature); ok {
			t.Fatal("accepted foreign route")
		}
	}
	msg := Addressed[int]{p, c, 4}
	step, ok := Route(tree, p, child, msg, feature)
	if !ok || step.Model() != 5 {
		t.Fatal(step)
	}
	parent := Lift(Next[int, int, None](step.Model()), step, func(x int) int { return x })
	f := parent.facts[0]
	tree = tree.Dispose(c)
	if !tree.Live(f.target) || f.target != p || f.msg != 7 {
		t.Fatal("committed fact lost")
	}
	tree, next := tree.Mount(p, "detail")
	if _, ok := Route(tree, p, child, msg, feature); ok || next == c {
		t.Fatal("old instance admitted")
	}
	tree = tree.Dispose(p)
	if tree.Live(next) || tree.Live(f.target) || !tree.Live(sibling) {
		t.Fatal("wrong subtree retired")
	}
}

func TestSubscriptionReplacementAndRetirement(t *testing.T) {
	s := newScheduler[string](t.Context(), nil, 1)
	defer s.close()
	tree, id := (Tree{}).Mount(Root(), "child")
	key := slot{id, "settings"}
	stopped := make(chan string, 2)
	watch := func(ctx context.Context, sub Subscription, emit func(string) bool) {
		emit(sub.Payload)
		<-ctx.Done()
		stopped <- sub.Payload
	}
	set := func(value string) {
		s.reconcile(tree, map[slot]Subscription{key: {Owner: id, Key: key.key, Kind: "prefs", Payload: value}}, watch)
	}
	set("A")
	old := <-s.done
	set("A")
	if s.next != 1 {
		t.Fatal("unchanged source restarted")
	}
	set("B")
	if _, ok := s.accept(old); ok {
		t.Fatal("stale props admitted")
	}
	for {
		item := <-s.done
		msg, ok := s.accept(item)
		if item.listenerEnded {
			continue
		}
		if !ok || msg != "B" {
			t.Fatal(msg)
		}
		break
	}
	s.reconcile(tree.Dispose(id), nil, watch)
	for range 2 {
		select {
		case <-stopped:
		case <-time.After(time.Second):
			t.Fatal("subscription leaked")
		}
	}
}

func TestCommandPolicies(t *testing.T) {
	for _, tc := range []struct {
		policy          Policy
		running, queued int
	}{{Queue, 1, 2}, {Parallel, 2, 1}, {SingleFlight, 1, 0}, {Latest, 1, 0}} {
		s := newScheduler(t.Context(), func(ctx context.Context, r Request) string { <-ctx.Done(); return "" }, 1)
		for range 3 {
			s.issue(Command{Key: "a", Policy: tc.policy, Limit: 2})
			s.pump()
		}
		if len(s.active) != tc.running || len(s.waiting[slot{Root(), "a"}]) != tc.queued {
			t.Error(tc)
		}
		if tc.policy == Queue {
			for n := uint64(1); n <= 3; n++ {
				s.pump()
				if _, ok := s.accept(result[string]{id: n}); !ok {
					t.Error(n)
				}
			}
		}
		s.close()
	}
}
