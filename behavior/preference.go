package behavior

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// PreferenceStore persists encoded preferences by key and distinguishes missing values from errors.
type PreferenceStore interface {
	Load(key string) ([]byte, bool, error)
	Save(key string, data []byte) error
	Delete(key string) error
}

// MemoryStore is scoped to the caller's application/session; no disk writes.
type MemoryStore struct {
	mu     sync.Mutex
	values map[string][]byte
}

// Load looks up the encoded preference in memory.
func (s *MemoryStore) Load(key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.values[key]
	return append([]byte(nil), v...), ok, nil
}

// Save stores the encoded preference under key in memory.
func (s *MemoryStore) Save(key string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.values == nil {
		s.values = map[string][]byte{}
	}
	s.values[key] = append([]byte(nil), v...)
	return nil
}

// Delete removes the key from the in-memory store.
func (s *MemoryStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, key)
	return nil
}

// FileStore stores caller-owned preferences inside a dedicated directory, not the
// user's browser cookie/session stores. Hashing keys prevents path traversal.
// Atomic rename preserves the previous value if a write fails before commit.
type FileStore struct{ Dir string }

func (s FileStore) path(key string) string {
	return filepath.Join(s.Dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(key))))
}

// Load reads a stored preference and distinguishes a missing key from an I/O failure.
func (s FileStore) Load(key string) ([]byte, bool, error) {
	if s.Dir == "" {
		return nil, false, errors.New("empty storage dir")
	}
	b, e := os.ReadFile(s.path(key))
	if errors.Is(e, os.ErrNotExist) {
		return nil, false, nil
	}
	return b, e == nil, e
}

// Save persists the encoded value for a preference key.
func (s FileStore) Save(key string, b []byte) error {
	if s.Dir == "" {
		return errors.New("empty storage dir")
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	f, e := os.CreateTemp(s.Dir, ".voa-pref-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), s.path(key))
}

// Delete removes the persisted preference for key.
func (s FileStore) Delete(key string) error {
	if s.Dir == "" {
		return errors.New("empty storage dir")
	}
	e := os.Remove(s.path(key))
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}

// Preference uses a closed option set. Persist before notifying; a failed save
// leaves the current choice unchanged. Controllers and subscribers run on owner thread.
type Preference[T comparable] struct {
	key       string
	value     T
	allowed   map[T]bool
	store     PreferenceStore
	nextID    uint64
	listeners map[uint64]func(T)
	order     []uint64
	notifying bool
	pending   []T
}

// NewPreference initializes a preference from its allowed choices and backing store.
func NewPreference[T comparable](key string, initial T, options []T, store PreferenceStore) (*Preference[T], error) {
	p := &Preference[T]{key: key, value: initial, store: store, allowed: map[T]bool{}, listeners: map[uint64]func(T){}}
	for _, v := range options {
		p.allowed[v] = true
	}
	if !p.allowed[initial] {
		return nil, errors.New("initial value outside allowed set")
	}
	if store != nil {
		b, ok, e := store.Load(key)
		if e != nil {
			return nil, e
		}
		if ok {
			var v T
			if e = json.Unmarshal(b, &v); e != nil {
				return nil, e
			}
			if !p.allowed[v] {
				return nil, errors.New("saved value outside allowed set")
			}
			p.value = v
		}
	}
	return p, nil
}
func (p *Preference[T]) Value() T { return p.value }
func (p *Preference[T]) Set(v T) error {
	if !p.allowed[v] {
		return errors.New("value outside allowed set")
	}
	if v == p.value {
		return nil
	}
	if p.store != nil {
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		if e = p.store.Save(p.key, b); e != nil {
			return e
		}
	}
	p.value = v
	p.pending = append(p.pending, v)
	if p.notifying {
		return nil
	}
	p.notifying = true
	defer func() { p.notifying = false }()
	for len(p.pending) > 0 {
		current := p.pending[0]
		p.pending = p.pending[1:]
		ids := append([]uint64(nil), p.order...)
		for _, id := range ids {
			if fn := p.listeners[id]; fn != nil {
				fn(current)
			}
		}
	}
	return nil
}
func (p *Preference[T]) Subscribe(fn func(T)) func() {
	if fn == nil {
		return func() {}
	}
	p.nextID++
	id := p.nextID
	p.listeners[id] = fn
	p.order = append(p.order, id)
	return func() {
		if p.listeners[id] == nil {
			return
		}
		delete(p.listeners, id)
		for i, v := range p.order {
			if v == id {
				p.order = append(p.order[:i], p.order[i+1:]...)
				break
			}
		}
	}
}

// Scheme names an appearance preference or a resolved system appearance.
type Scheme string

// Scheme choices select a fixed appearance or follow the system.
const (
	SchemeLight  Scheme = "light"
	SchemeDark   Scheme = "dark"
	SchemeSystem Scheme = "system"
)

// ColorScheme combines a saved appearance preference with the current system setting.
type ColorScheme struct {
	Preference *Preference[Scheme]
	System     Scheme
	listeners  map[uint64]func(Scheme)
	nextID     uint64
	resolved   Scheme
}

// NewColorScheme binds a stored appearance choice to the initial system scheme.
func NewColorScheme(key string, initial, system Scheme, store PreferenceStore) (*ColorScheme, error) {
	p, e := NewPreference(key, initial, []Scheme{SchemeLight, SchemeDark, SchemeSystem}, store)
	if e != nil {
		return nil, e
	}
	c := &ColorScheme{Preference: p, listeners: map[uint64]func(Scheme){}}
	c.SetSystem(system)
	p.Subscribe(func(Scheme) { c.notifyResolved() })
	return c, nil
}

// SetSystem updates the system appearance used by automatic mode.
func (c *ColorScheme) SetSystem(v Scheme) {
	if v == SchemeDark {
		c.System = v
	} else {
		c.System = SchemeLight
	}
	c.notifyResolved()
}

// Resolved returns the effective appearance after applying the system preference.
func (c *ColorScheme) Resolved() Scheme {
	v := c.Preference.Value()
	if v == SchemeSystem {
		return c.System
	}
	return v
}

// PreferenceSnapshot lets an application read the restored preference before it
// creates its first frame, the native counterpart to a web preferences script.
func (p *Preference[T]) Snapshot() map[string]T { return map[string]T{p.key: p.value} }

// Subscribe observes resolved colors, including platform color changes while the
// preference is system. Explicit light/dark overrides suppress system changes.
func (c *ColorScheme) Subscribe(fn func(Scheme)) func() {
	if fn == nil {
		return func() {}
	}
	c.nextID++
	id := c.nextID
	c.listeners[id] = fn
	return func() { delete(c.listeners, id) }
}
func (c *ColorScheme) notifyResolved() {
	value := c.Resolved()
	if value == c.resolved {
		return
	}
	c.resolved = value
	ids := make([]uint64, 0, len(c.listeners))
	for id := range c.listeners {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if fn := c.listeners[id]; fn != nil {
			fn(value)
		}
	}
}
