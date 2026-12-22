package main

import (
	"runtime"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

func action(name string, revision uint64) targetedSample {
	return targetedSample{pointerSample: pointerSample{kind: 4}, target: unified.Event{Revision: revision, Kind: name}}
}

func TestSceneOwnershipAndReorder(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := startApp(newApp)
	defer s.close()
	if c := <-s.replies; c.err != nil {
		t.Fatal(c.err)
	}
	if s.appTID == threadid.Current() {
		t.Fatal("shared OS thread")
	}
	before, ok, err := s.mail.After(0)
	if err != nil || !ok {
		t.Fatal("missing initial scene", err)
	}
	first, err := ui.MountScene(before.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range first.Nodes {
		if n.Action != nil {
			t.Fatal("callback crossed scene boundary")
		}
	}
	s.input <- []targetedSample{action(reorder, 2), action(retarget, 1)}
	if c := <-s.replies; c.layout || !c.springRight {
		t.Fatal("accepted future revision or lost valid action")
	}
	s.input <- []targetedSample{action(reorder, 1), action(play, 1)}
	if c := <-s.replies; c.err != nil || !c.layout || !c.play {
		t.Fatalf("lost ordered actions %+v", c)
	}
	after, ok, err := s.mail.After(1)
	if err != nil || !ok || after.Revision != 2 {
		t.Fatal("missing reordered scene", err)
	}
	next, err := ui.MountScene(after.Root, first)
	if err != nil {
		t.Fatal(err)
	}
	if first.Nodes[tileKey(2)] != next.Nodes[tileKey(2)] {
		t.Fatal("recreated retained tile")
	}
	for i, k := range first.Rows {
		if k == tileKey(0) && next.Rows[i] != tileKey(2) {
			t.Fatal("tile order did not change")
		}
	}
}

func TestAnimationContinuesDuringAppStall(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	s := startApp(func() *app {
		a := newApp()
		a.actions[play] = func() { close(entered); <-resume }
		return a
	})
	defer s.close()
	defer close(resume)
	if init := <-s.replies; init.err != nil {
		t.Fatal(init.err)
	}
	s.input <- []targetedSample{action(play, 1)}
	<-entered
	l := &lab{Renderer: unified.NewRenderer(nil, nil), app: s, pending: 1}
	x := l.Engine.Track(0)
	x.To(280, motion.DefaultSpring)
	for _, at := range []time.Duration{time.Millisecond * 16, time.Millisecond * 32, time.Second * 3} {
		prev := x.Value()
		redraw, quit, err := l.update(at, nil)
		if err != nil || quit || !redraw || x.Value() == prev {
			t.Fatal("render clock stopped while waiting for app", at)
		}
	}
	if x.Value() != 280 || l.Engine.Active() {
		t.Fatal("spring did not settle")
	}
	if redraw, _, _ := l.update(4*time.Second, nil); redraw {
		t.Fatal("idle redraw")
	}
}

func TestDisplayCadence(t *testing.T) {
	for _, hz := range []int{60, 75, 120, 144, 240} {
		if frameInterval(hz) != time.Second/time.Duration(hz) {
			t.Fatal("incorrect interval", hz)
		}
	}
	if frameInterval(0) != time.Second/120 {
		t.Fatal("missing refresh fallback")
	}
}
