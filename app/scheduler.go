package app

import (
	"context"
	"fmt"
	"sync"

	transport "github.com/Maxiviper117/voa/internal/runtime"
)

// Failure classifies a terminal outcome that the service could not supply.
type Failure uint8

const (
	// Rejected indicates that no worker started for this request.
	Rejected Failure = iota
	// Unknown indicates that a worker or result handler failed after dispatch.
	Unknown
)

const maxCommands = 64
const maxWorkers = 8

type result[Msg any] struct {
	id            uint64
	request       Request
	listenerEnded bool
	msg           Msg
	fault         error
	subscription  slot
}

type job struct {
	request Request
	cancel  context.CancelFunc
}
type scheduler[Msg any] struct {
	ctx       context.Context
	cancel    context.CancelFunc
	service   Service[Msg]
	done      chan result[Msg]
	active    map[uint64]job
	waiting   map[slot][]Request
	listeners map[slot]listener
	ended     map[slot]Subscription
	watching  map[uint64]slot
	wanted    map[slot]Subscription
	watch     Watch[Msg]
	next      uint64
	tree      Tree
	workers   sync.WaitGroup
	running   map[uint64]bool
}

func newScheduler[Msg any](parent context.Context, service Service[Msg], capacity int) *scheduler[Msg] {
	ctx, cancel := context.WithCancel(parent)
	return &scheduler[Msg]{ctx: ctx, cancel: cancel, service: service, done: make(chan result[Msg], capacity), running: map[uint64]bool{}, active: map[uint64]job{}, waiting: map[slot][]Request{}, listeners: map[slot]listener{}, ended: map[slot]Subscription{}, watching: map[uint64]slot{}}
}

func (s *scheduler[Msg]) close() {
	clear(s.active)
	clear(s.listeners)
	s.cancel()
	clear(s.waiting)
	s.workers.Wait()
}

func (s *scheduler[Msg]) validate(commands []Command) error {
	for _, c := range commands {
		if s.service == nil || c.Key == "" || (c.Kind == "" && c.input == nil) || c.Policy > Parallel || c.Policy == Latest && c.Operation != "" || c.Policy == Parallel && c.Limit < 1 {
			return fmt.Errorf("invalid command %q", c.Kind)
		}
	}
	return nil
}

func (s *scheduler[Msg]) issue(c Command) *Request {
	if s.ctx.Err() != nil {
		return nil
	}
	key := slot{c.Owner, c.Key}
	s.next++
	r := Request{Command: c, ID: s.next, Parent: s.tree.parents[c.Owner]}
	for id, j := range s.active {
		if j.request.Key != c.Key || j.request.Owner != c.Owner {
			continue
		}
		if c.Policy == Latest && j.request.Policy == Latest {
			delete(s.active, id)
			j.cancel()
		} else if c.Policy != j.request.Policy || c.Limit != j.request.Limit || c.Policy == SingleFlight {
			return &r
		}
	}
	if q := s.waiting[key]; len(q) > 0 {
		if q[0].Policy != r.Policy || q[0].Limit != r.Limit || c.Policy == SingleFlight {
			return &r
		}
		if c.Policy == Latest {
			delete(s.waiting, key)
		}
	}
	total := 0
	for _, q := range s.waiting {
		total += len(q)
	}
	if total >= maxCommands {
		return &r
	}
	s.waiting[key] = append(s.waiting[key], r)
	return nil
}

// pump runs only after commit or explicit retirement. Canceled workers retain
// their physical permit until the actor observes the worker's final result.
func (s *scheduler[Msg]) pump() {
	for len(s.running) < maxWorkers && s.ctx.Err() == nil {
		var next Request
		var chosen slot
		for k, q := range s.waiting {
			if !s.tree.Live(k.owner) {
				delete(s.waiting, k)
				continue
			}
			r := q[0]
			limit := 1
			if r.Policy == Parallel {
				limit = r.Limit
			}
			for _, j := range s.active {
				if j.request.Key == k.key && j.request.Owner == k.owner {
					limit--
				}
			}
			if limit > 0 && (next.ID == 0 || r.ID < next.ID) {
				next = r
				chosen = k
			}
		}
		if next.ID == 0 {
			return
		}
		q := s.waiting[chosen]
		if len(q) == 1 {
			delete(s.waiting, chosen)
		} else {
			s.waiting[chosen] = q[1:]
		}
		s.start(next)
	}
}

func (s *scheduler[Msg]) start(r Request) {
	ctx, cancel := context.WithCancel(s.ctx)
	s.running[r.ID] = true
	s.active[r.ID] = job{r, cancel}
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		out := result[Msg]{id: r.ID, request: r}
		func() {
			defer func() {
				if recover() != nil {
					out.fault = fmt.Errorf("service failed for request %d", r.ID)
				}
			}()
			out.msg = s.service(ctx, r)
		}()
		// Full completion lanes apply backpressure to workers only. Cancellation
		// retires this identity before a blocked producer can publish a late result.
		select {
		case s.done <- out:
		case <-s.ctx.Done():
		}
	}()
}

func (s *scheduler[Msg]) accept(out result[Msg]) (Msg, bool) {
	if out.listenerEnded {
		var zero Msg
		k := out.subscription
		if tracked, ok := s.watching[out.id]; !ok || tracked != k {
			return zero, false
		}
		delete(s.watching, out.id)
		l, exists := s.listeners[k]
		current := exists && l.id == out.id
		if current {
			delete(s.listeners, k)
			l.cancel()
			s.ended[k] = l.source
		}
		s.startListeners()
		return zero, current && out.fault != nil && s.ctx.Err() == nil
	}
	if out.subscription.key != "" {
		l, live := s.listeners[out.subscription]
		return out.msg, live && l.id == out.id && s.ctx.Err() == nil
	}
	j, ok := s.active[out.id]
	if !s.running[out.id] || s.ctx.Err() != nil {
		var zero Msg
		return zero, false
	}
	delete(s.running, out.id)
	if !ok {
		s.pump()
		var zero Msg
		return zero, false
	}
	delete(s.active, out.id)
	j.cancel()
	return out.msg, true
}

// receive alternates priority whenever both lanes have work. A blocking
// select is reached only if the preferred lane was observed empty.
func receive[Msg any](ctx context.Context, in <-chan transport.Event, done <-chan result[Msg], preferResult bool) (e transport.Event, r result[Msg], completion, ok bool) {
	if preferResult {
		select {
		case r = <-done:
			return e, r, true, true
		default:
		}
	} else {
		select {
		case e = <-in:
			return e, r, false, true
		default:
		}
	}
	select {
	case <-ctx.Done():
		return
	case r = <-done:
		return e, r, true, true
	case e = <-in:
		return e, r, false, true
	}
}
