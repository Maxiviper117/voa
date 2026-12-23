package main

import (
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

func TestStudyReplayAndRest(t *testing.T) {
	for _, s := range studies {
		t.Run(s.title, func(t *testing.T) {
			e := motion.New()
			layers := [3]render.Layer{}
			for i := range layers {
				layers[i] = render.Layer{X: e.Track(0), Y: e.Track(0), Scale: e.Track(1), Opacity: e.Track(1)}
				s.play(layers[i], i)
			}
			e.AdvanceTo(170 * time.Millisecond)
			if !e.Active() {
				t.Fatal("no motion")
			}
			for i, l := range layers {
				s.replay(l, i)
			}
			e.AdvanceTo(5 * time.Second)
			if e.Active() {
				t.Fatal("timeline did not settle")
			}
			for _, l := range layers {
				if l.X.Value() != 0 || l.Y.Value() != 0 || l.Opacity.Value() != 1 || l.Scale.Value() != 1 {
					t.Fatal("study did not return to rest")
				}
			}
		})
	}
}

func TestGalleryNavigation(t *testing.T) {
	a := newInteractiveApp()
	var m unified.Mailbox
	if err := a.publish(&m); err != nil {
		t.Fatal(err)
	}
	c := a.handle([]targetedSample{action(more, 1)}, &m)
	if !c.layout || c.study != all || c.err != nil {
		t.Fatal(c)
	}
	s, ok, err := m.After(1)
	if !ok || err != nil {
		t.Fatal(err)
	}
	tree, err := ui.MountScene(s.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Rows) != 3*len(studies) {
		t.Fatal(len(tree.Rows))
	}
	for _, study := range studies {
		if c := a.handle([]targetedSample{action(study.title, 2)}, &m); c.study != study.title || c.layout {
			t.Fatal(c)
		}
	}
	if c := a.handle([]targetedSample{action(back, 2)}, &m); !c.layout || c.err != nil {
		t.Fatal(c)
	}
	if c := a.handle([]targetedSample{action(all, 2)}, &m); c.study != "" {
		t.Fatal("stale replay")
	}
}
