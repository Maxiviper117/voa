package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"sync"
	"time"

	"github.com/Maxiviper117/voa/app"
)

type database struct {
	Titles     map[int]string
	Operations map[string]string
}
type store struct {
	sync.Mutex
	path      string
	data      database
	dropReply bool
}

func load(path string) (*store, error) {
	s := &store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = database{map[int]string{}, map[string]string{}}
		for i := 1; i <= 1200; i++ {
			team := []string{"Atlas", "Studio", "Beacon", "Launch", "Harbor", "Orbit"}[(i-1)%6]
			s.data.Titles[i] = fmt.Sprintf("%s project %04d", team, i)
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &s.data); err != nil {
		return nil, err
	}
	if len(s.data.Titles) == 0 || s.data.Operations == nil {
		return nil, errors.New("invalid workspace database")
	}
	return s, nil
}

// One local writer owns both records and the idempotency ledger. A read
// cannot create a write. Retrying the same ID with different data fails.
func (s *store) persist(r app.Request) bool {
	s.Lock()
	defer s.Unlock()
	in, ok := app.Input[persistProject](r)
	if !ok || r.Operation == "" || s.data.Titles[in.ID] == "" {
		return false
	}
	ledger := fmt.Sprintf("%d\n%s", in.ID, in.Title)
	if prior, ok := s.data.Operations[r.Operation]; ok {
		return prior == ledger
	}
	if in.CheckOnly {
		return false
	}

	next := database{maps.Clone(s.data.Titles), maps.Clone(s.data.Operations)}
	next.Titles[in.ID] = in.Title
	next.Operations[r.Operation] = ledger
	dir := filepath.Dir(s.path)
	if os.MkdirAll(dir, 0700) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, "workspace-*.tmp")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(next)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil || os.Rename(f.Name(), s.path) != nil {
		return false
	}
	s.data = next
	if s.dropReply {
		s.dropReply = false
		return false
	}
	return true
}

func (s *store) service(ctx context.Context, r app.Request) message {
	if query, ok := app.Input[searchProjects](r); ok {
		select {
		case <-ctx.Done():
			return message{}
		case <-time.After(180 * time.Millisecond):
		}
		s.Lock()
		titles := s.data.Titles
		s.Unlock()
		return message{Kind: "results", Rows: search(titles, string(query))}
	}
	result := edit{Kind: "unknown", Operation: r.Operation}
	if ctx.Err() == nil && s.persist(r) {
		result.Kind = "saved"
	}
	return message{Kind: "edit", Edit: app.Addressed[edit]{Parent: r.Parent, Child: r.Owner, Message: result}}
}

func watchClock(ctx context.Context, sub app.Subscription, emit func(message) bool) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if !emit(message{Kind: "clock", Text: now.Format("15:04:05")}) {
				return
			}
		}
	}
}
