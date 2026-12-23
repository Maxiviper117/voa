package app

import (
	"context"
	"fmt"
)

// Subscription describes one long-lived input source. A changed payload
// replaces its worker even when the key is unchanged.
type Subscription struct {
	Owner              Mount
	Key, Kind, Payload string
}

// Watch delivers values until the source ends or the scope is retired.
// Return and panic retire the current descriptor until it changes or is removed.
// A panic also invokes Program.Fault while the generation remains current.
// Emit blocks the worker under backpressure and returns false on cancellation.
type Watch[Msg any] func(ctx context.Context, source Subscription, emit func(Msg) bool)

type listener struct {
	source Subscription
	id     uint64
	cancel context.CancelFunc
}

func (s *scheduler[Msg]) reconcile(tree Tree, wanted map[slot]Subscription, watch Watch[Msg]) {
	s.tree = tree
	var retire []context.CancelFunc
	for id, j := range s.active {
		if !tree.Live(j.request.Owner) {
			delete(s.active, id)
			retire = append(retire, j.cancel)
		}
	}
	for key := range s.waiting {
		if !tree.Live(key.owner) {
			delete(s.waiting, key)
		}
	}
	for k, l := range s.listeners {
		if wanted[k] != l.source {
			delete(s.listeners, k)
			retire = append(retire, l.cancel)
		}
	}
	for _, cancel := range retire {
		cancel()
	}
	for k, source := range s.ended {
		if wanted[k] != source {
			delete(s.ended, k)
		}
	}
	s.wanted, s.watch = wanted, watch
	s.startListeners()
}

const maxSubscriptions = 8

func (s *scheduler[Msg]) startListeners() {
	watch := s.watch
	for k, source := range s.wanted {
		if len(s.watching) >= maxSubscriptions || s.ctx.Err() != nil {
			return
		}
		if _, exists := s.listeners[k]; exists || s.ended[k] == source {
			continue
		}
		ctx, cancel := context.WithCancel(s.ctx)
		s.next++
		id := s.next
		s.listeners[k] = listener{source, id, cancel}
		s.watching[id] = k
		s.workers.Add(1)
		go func() {
			defer s.workers.Done()
			defer func() {
				end := result[Msg]{id: id, subscription: k, listenerEnded: true}
				if recover() != nil {
					end.fault = fmt.Errorf("subscription %q failed", source.Kind)
				}
				select {
				case s.done <- end:
				case <-s.ctx.Done():
				}
			}()
			watch(ctx, source, func(msg Msg) bool {
				if ctx.Err() != nil {
					return false
				}
				select {
				case s.done <- result[Msg]{msg: msg, id: id, subscription: k}:
					return true
				case <-ctx.Done():
					return false
				}
			})
		}()
	}
}
