package app

import (
	"fmt"
	"sync"
)

// Entry contains only counters. Sequence is the accepted scene revision.
// Selector and patch statistics are cumulative. Commands counts this step.
type Entry struct {
	Sequence                            uint64
	Commands                            int
	Evaluations, Invalidations, Patches uint64
}

type delivery[M, Msg any] struct {
	before M
	msg    Msg
	entry  Entry
}

// History retains immutable messages privately for a single program run.
// Its zero value holds at most 64 accepted transitions. Never log payloads.
type History[M, Msg any] struct {
	mu    sync.Mutex
	items []delivery[M, Msg]
}

func (h *History[M, Msg]) record(m M, msg Msg, e Entry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.items) == 64 {
		copy(h.items, h.items[1:])
		h.items = h.items[:63]
	}
	h.items = append(h.items, delivery[M, Msg]{m, msg, e})
}

// Entries returns redacted metadata in actor delivery order.
func (h *History[M, Msg]) Entries() []Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	entries := make([]Entry, len(h.items))
	for i, d := range h.items {
		entries[i] = d.entry
	}
	return entries
}

// Replay starts from the oldest retained checkpoint and returns an inert
// preview through sequence. The provided program must match the original.
func (h *History[M, Msg]) Replay(p Program[M, Msg], sequence uint64) (*Story[M, Msg], error) {
	h.mu.Lock()
	items := append([]delivery[M, Msg](nil), h.items...)
	h.mu.Unlock()
	if len(items) == 0 || sequence < items[0].entry.Sequence || sequence > items[len(items)-1].entry.Sequence {
		return nil, fmt.Errorf("revision outside retained history")
	}
	p.History = nil
	p.Initial = p.Clone(items[0].before)
	p.Init = nil
	s, err := NewStory(p)
	if err != nil {
		return nil, err
	}
	for _, d := range items {
		if d.entry.Sequence > sequence {
			break
		}
		if err = s.Send(d.msg); err != nil {
			s.Close()
			return nil, err
		}
	}
	return s, nil
}
