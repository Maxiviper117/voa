package main

import (
	"fmt"
	"runtime"
	"time"

	"github.com/Maxiviper117/voa/behavior"
	"github.com/Maxiviper117/voa/demo/pages"
	"github.com/Maxiviper117/voa/internal/threadid"
	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

const (
	springKey = "spring"
	dragKey   = "drag"
	retarget  = "Retarget spring"
	play      = "Play sequence"
	reorder   = "Reorder cards"
	reset     = "Reset gesture"
)

func tileKey(i int) string    { return fmt.Sprintf("tile-%d", i) }
func staggerKey(i int) string { return fmt.Sprintf("step-%d", i) }

// A batch transfers only values. Positions refer to the last presented frame.
type targetedSample struct {
	pointerSample
	target unified.Event
	offset float64
}

type changes struct {
	study                         string
	layout, retarget, play, reset bool
	springRight                   bool
	drag                          dragUpdate
	err                           error
}

type app struct {
	page         pages.MotionLab
	tags         map[*ui.Node]ui.Binding
	actions      map[string]func()
	revision     uint64
	viewRevision uint64
	right        bool
	gesture      gesture
	pending      changes
}

func newApp() *app {
	a := &app{tags: make(map[*ui.Node]ui.Binding), actions: make(map[string]func()), gesture: newGesture()}
	a.page = pages.NewMotionLab(pages.MotionActions{
		Retarget: func() {
			a.right = !a.right
			a.pending.retarget = true
			a.pending.springRight = a.right
		},
		Play: func() { a.pending.play = true },
		Reset: func() {
			a.pending.reset = true
			a.pending.drag = dragUpdate{}
		},
		Reorder: func() {
			tiles := a.page.Tiles.Children
			last := tiles[len(tiles)-1]
			copy(tiles[1:], tiles)
			tiles[0] = last
			a.pending.layout = true
		},
	})
	a.tags[a.page.Drag] = ui.Binding{Key: dragKey, Row: true, Action: dragKey}
	a.tags[a.page.Spring] = ui.Binding{Key: springKey, Row: true}
	for i, node := range a.page.Timeline.Children {
		a.tags[node] = ui.Binding{Key: staggerKey(i), Row: true}
	}
	for i, node := range a.page.Tiles.Children {
		a.tags[node] = ui.Binding{Key: tileKey(i), Row: true}
	}
	for _, name := range []string{retarget, play, reorder, reset} {
		n := a.page.Root.Find(name)
		a.tags[n] = ui.Binding{Action: name}
		a.actions[name] = n.Action
	}
	return a
}

func (a *app) publish(mail *unified.Mailbox) error {
	a.revision++
	return mail.Publish(ui.Scene{Revision: a.revision, Width: 1160, Height: 780, Root: ui.ExportTree(a.page.Root, a.tags)})
}

func (a *app) handle(batch []targetedSample, mail *unified.Mailbox) changes {
	a.pending = changes{}
	for _, s := range batch {
		// Reordering tiles leaves all button and gesture identities intact.
		if s.target.Kind != "" && s.target.Revision < a.viewRevision {
			continue
		}
		if s.target.Revision > a.revision || (s.target.Kind != "" && s.target.Revision == 0) {
			continue
		}
		if update, ok := a.gesture.handle(s); ok {
			a.pending.drag = update
		} else if s.kind == 4 {
			if action := a.actions[s.target.Kind]; action != nil {
				action()
				if s.target.Kind == more || s.target.Kind == back {
					a.viewRevision = a.revision + 1
					break
				}
			}
		}
	}
	if a.pending.layout {
		a.pending.err = a.publish(mail)
	}

	return a.pending
}

// Only the app thread touches the original page, its callbacks and gesture state.
// Structural changes use the shared serialized mailbox. Transient motion updates
// travel in FIFO order without serializing or laying out a new tree per sample.
type session struct {
	mail           unified.Mailbox
	input          chan []targetedSample
	replies        chan changes
	stop, done     chan struct{}
	appTID, builds int
}

func startApp(build func() *app) *session {
	const capacity = 64
	s := &session{
		input:   make(chan []targetedSample, capacity),
		replies: make(chan changes, capacity),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go s.serve(build)
	return s
}

func (s *session) serve(build func() *app) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(s.done)
	s.appTID = threadid.Current()
	a := build()
	s.builds++
	s.replies <- changes{err: a.publish(&s.mail), layout: true}
	for {
		select {
		case <-s.stop:
			return
		case events := <-s.input:
			result := a.handle(events, &s.mail)
			select {
			case s.replies <- result:
			case <-s.stop:
				return
			}
		}
	}
}

func (s *session) close() {
	close(s.stop)
	<-s.done
}

type gesture struct {
	drag         *behavior.Drag
	velocity     *behavior.VelocityTracker
	pressTime    uint32
	originOffset float64
}

func newGesture() gesture {
	return gesture{drag: behavior.NewDrag(0), velocity: behavior.CreateVelocityTracker(100 * time.Millisecond)}
}

type dragUpdate struct {
	changed, released bool
	x, velocity, goal float64
}

func (g *gesture) handle(s targetedSample) (dragUpdate, bool) {
	point := behavior.Point{X: s.x, Y: s.y}
	var move behavior.DragEvent
	var ok bool
	switch s.kind {
	case 2:
		if s.target.Kind != dragKey {
			return dragUpdate{}, false
		}
		move, ok = g.drag.Press(0, point)
		if ok {
			g.pressTime = s.ticks
			g.originOffset = s.offset
			g.velocity.Reset()
		}
	case 3:
		move, ok = g.drag.Move(0, point)
	case 4:
		move, ok = g.drag.End(0, point)
	}
	if !ok {
		return dragUpdate{}, false
	}
	elapsed := time.Duration(s.ticks-g.pressTime) * time.Millisecond
	g.velocity.Add(elapsed, point)
	v := behavior.Clamp(g.velocity.Velocity(elapsed).X, -1500, 1500)
	x := behavior.Clamp(g.originOffset+move.Total.X, 0, 280)
	u := dragUpdate{changed: true, x: x, velocity: v, released: move.Ended}
	if x+v*.07 > 140 {
		u.goal = 280
	}
	return u, true
}
