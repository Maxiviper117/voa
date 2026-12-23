package app

import (
	"context"
	"fmt"
	"sync"

	transport "github.com/Maxiviper117/voa/internal/runtime"
)

type result[Msg any] struct {
	id    uint64
	msg   Msg
	fault error
}

type job struct {
	request Request
	cancel  context.CancelFunc
}
type scheduler[Msg any] struct {
	ctx     context.Context
	cancel  context.CancelFunc
	service Service[Msg]
	done    chan result[Msg]
	active  map[uint64]job
	waiting map[string][]Request
	next    uint64
	workers sync.WaitGroup
}

func newScheduler[Msg any](parent context.Context, service Service[Msg], capacity int) *scheduler[Msg] {
	ctx, cancel := context.WithCancel(parent)
	return &scheduler[Msg]{ctx: ctx, cancel: cancel, service: service, done: make(chan result[Msg], capacity), active: map[uint64]job{}, waiting: map[string][]Request{}}
}

func (s *scheduler[Msg]) close() {
	clear(s.active)
	s.cancel()
	clear(s.waiting)
	s.workers.Wait()
}

func (s *scheduler[Msg]) validate(commands []Command) error {
	for _, c := range commands {
		if s.service == nil || c.Key == "" || c.Kind == "" || c.Policy > Parallel || c.Policy == Latest && c.Operation != "" || c.Policy == Parallel && c.Limit < 1 {
			return fmt.Errorf("invalid command %q", c.Kind)
		}
	}
	return nil
}

func (s *scheduler[Msg]) issue(c Command) {
	if s.ctx.Err() != nil {
		return
	}
	running := 0
	for id, j := range s.active {
		if j.request.Key != c.Key {
			continue
		}
		if c.Policy == Latest {
			delete(s.active, id)
			j.cancel()
		} else {
			running++
		}
	}
	if c.Policy == Latest {
		delete(s.waiting, c.Key)
	}
	if c.Policy == SingleFlight && running > 0 {
		return
	}
	s.next++
	r := Request{Command: c, ID: s.next}
	if c.Policy == Queue && running > 0 || c.Policy == Parallel && running >= c.Limit {
		s.waiting[c.Key] = append(s.waiting[c.Key], r)
		return
	}
	s.start(r)
}

func (s *scheduler[Msg]) start(r Request) {
	ctx, cancel := context.WithCancel(s.ctx)
	s.active[r.ID] = job{r, cancel}
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		out := result[Msg]{id: r.ID}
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
		case <-ctx.Done():
		}
	}()
}

func (s *scheduler[Msg]) accept(out result[Msg]) (Msg, bool) {
	j, ok := s.active[out.id]
	if !ok || s.ctx.Err() != nil {
		var zero Msg
		return zero, false
	}
	delete(s.active, out.id)
	j.cancel()
	key := j.request.Key
	if q := s.waiting[key]; len(q) > 0 {
		if len(q) == 1 {
			delete(s.waiting, key)
		} else {
			s.waiting[key] = q[1:]
		}
		s.start(q[0])
	}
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
