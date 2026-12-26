// Package runtime coordinates immutable scene publication and ordered input.
// Queue has one producer; its consumer may run on another goroutine.
package runtime

import (
	"encoding/json"
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"github.com/Maxiviper117/voa/style"
	"sync/atomic"
)

type message struct {
	revision uint64
	wire     string
}

// Mailbox stores the latest scene for transfer from the app to the render thread.
type Mailbox struct {
	latest atomic.Pointer[message]
	notify func()
}

// SetNotifier installs an advisory non-blocking wake callback before the
// publisher starts. The latest revision remains authoritative if a wake fails.
func (m *Mailbox) SetNotifier(notify func()) { m.notify = notify }

// Pending reports the availability of a newer revision without decoding it.
func (m *Mailbox) Pending(rev uint64) bool {
	p := m.latest.Load()
	return p != nil && p.revision > rev
}

// Publish encodes a scene for independent consumption by the renderer.
func (m *Mailbox) Publish(scene scene.Scene) error {
	publish, err := m.Stage(scene)
	if err != nil {
		return err
	}
	return publish()
}

// Stage freezes a candidate before the actor commits its model. Publication
// still rejects any revision overtaken by another writer.
func (m *Mailbox) Stage(scene scene.Scene) (func() error, error) {
	raw, err := json.Marshal(scene)
	if err != nil {
		return nil, err
	}
	if scene.Revision == 0 {
		return nil, fmt.Errorf("zero revision")
	}
	item := &message{scene.Revision, string(raw)}
	if p := m.latest.Load(); p != nil && p.revision >= item.revision {
		return nil, fmt.Errorf("stale scene")
	}
	return func() error {
		for {
			p := m.latest.Load()
			if p != nil && p.revision >= item.revision {
				return fmt.Errorf("stale scene")
			}
			if m.latest.CompareAndSwap(p, item) {
				if m.notify != nil {
					m.notify()
				}
				return nil
			}
		}
	}, nil
}

// After decodes the latest scene if its revision exceeds rev.
func (m *Mailbox) After(rev uint64) (scene.Scene, bool, error) {
	p := m.latest.Load()
	if p == nil || p.revision <= rev {
		return scene.Scene{}, false, nil
	}
	var s scene.Scene
	e := json.Unmarshal([]byte(p.wire), &s)
	return s, e == nil, e
}

// Event identifies an input action and the presented revision that produced it.
type Event struct {
	receipt       chan Delivery
	Control       *scene.ControlFrame
	FontRejection *style.FontAxisRejection
	Drop          *scene.DropEvent
	Seq, Revision uint64
	Kind          string
	Target        scene.KeyRef
	FocusToken    uint64
	Text          string
}

// Queue buffers input events for delivery to the application thread.
type Queue struct {
	ch  chan Event
	seq uint64
}

// NewQueue allocates an event queue with the requested capacity.
func NewQueue(cap int) *Queue { return &Queue{ch: make(chan Event, cap)} }

// Offer attempts to enqueue an event without blocking the producer.
func (q *Queue) Offer(e Event) bool {
	e.Seq = q.seq + 1
	select {
	case q.ch <- e:
		q.seq++
		return true
	default:
		return false
	}
}

// Events returns the receive side of the input queue.
func (q *Queue) Events() <-chan Event { return q.ch }

// Delivery identifies the committed revision at the end of one input turn.
// A validated no-op can acknowledge the same revision it started from.
type Delivery struct {
	Revision  uint64
	Err       error
	Clipboard scene.ClipboardRequest
}

// OfferTracked gives the producer a unique one-shot receipt. A nil channel
// indicates backpressure. Only consumers that call Acknowledge support it.
func (q *Queue) OfferTracked(e Event) <-chan Delivery {
	e.receipt = make(chan Delivery, 1)
	if !q.Offer(e) {
		return nil
	}
	return e.receipt
}

// Acknowledge completes an input turn without waiting for the renderer.
func (e Event) Acknowledge(rev uint64, err error) {
	if e.receipt != nil {
		e.receipt <- Delivery{Revision: rev, Err: err}
	}
}

// AcknowledgeControl transfers an accepted input turn's OS intent, exactly once.
func (e Event) AcknowledgeControl(rev uint64, err error, request scene.ClipboardRequest) {
	if e.receipt != nil {
		e.receipt <- Delivery{Revision: rev, Err: err, Clipboard: request}
	}
}
