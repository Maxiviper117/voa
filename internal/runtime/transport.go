// Package runtime coordinates immutable scene publication and ordered input.
// Queue has one producer; its consumer may run on another goroutine.
package runtime

import (
	"encoding/json"
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"sync/atomic"
)

type message struct {
	revision uint64
	wire     string
}
type Mailbox struct{ latest atomic.Pointer[message] }

func (m *Mailbox) Publish(scene scene.Scene) error {
	raw, e := json.Marshal(scene)
	if e != nil {
		return e
	}
	if scene.Revision == 0 {
		return fmt.Errorf("zero revision")
	}
	item := &message{scene.Revision, string(raw)}
	for {
		p := m.latest.Load()
		if p != nil && p.revision >= item.revision {
			return fmt.Errorf("stale scene")
		}
		if m.latest.CompareAndSwap(p, item) {
			return nil
		}
	}
}
func (m *Mailbox) After(rev uint64) (scene.Scene, bool, error) {
	p := m.latest.Load()
	if p == nil || p.revision <= rev {
		return scene.Scene{}, false, nil
	}
	var s scene.Scene
	e := json.Unmarshal([]byte(p.wire), &s)
	return s, e == nil, e
}

type Event struct {
	Seq, Revision uint64
	Kind          string
	Target        scene.KeyRef
	FocusToken    uint64
	Text          string
}
type Queue struct {
	ch  chan Event
	seq uint64
}

func NewQueue(cap int) *Queue { return &Queue{ch: make(chan Event, cap)} }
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
func (q *Queue) Events() <-chan Event { return q.ch }
