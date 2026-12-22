package behavior

import (
	"errors"
	"os"
	"testing"
)

func TestPreferenceStorage(t *testing.T) {
	s := FileStore{Dir: t.TempDir()}
	key := "../escape"
	p, e := NewPreference(key, "one", []string{"one", "two"}, s)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	unsub := p.Subscribe(func(v string) {
		calls++
		if v != "two" {
			t.Fatal(v)
		}
	})
	if e = p.Set("two"); e != nil || p.Value() != "two" || calls != 1 {
		t.Fatal(e, calls)
	}
	if e = p.Set("two"); e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
	unsub()
	if e = p.Set("one"); e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
	if e = p.Set("two"); e != nil {
		t.Fatal(e)
	}
	files, e := os.ReadDir(s.Dir)
	if e != nil || len(files) != 1 {
		t.Fatal(e, files)
	}
	q, e := NewPreference(key, "one", []string{"one", "two"}, s)
	if e != nil || q.Value() != "two" {
		t.Fatal(e)
	}
	if e = q.Set("no"); e == nil || q.Value() != "two" {
		t.Fatal("invalid write")
	}
	if e = s.Delete(key); e != nil {
		t.Fatal(e)
	}
	if _, ok, e := s.Load(key); e != nil || ok {
		t.Fatal("delete")
	}
}

type badStore struct{ MemoryStore }

func (s *badStore) Save(string, []byte) error { return errors.New("disk full") }
func TestFailedPersistenceNoChange(t *testing.T) {
	p, e := NewPreference("x", 1, []int{1, 2}, &badStore{})
	if e != nil {
		t.Fatal(e)
	}
	p.Subscribe(func(int) { t.Fatal("uncommitted notification") })
	if e = p.Set(2); e == nil || p.Value() != 1 {
		t.Fatal(e, p.Value())
	}
}
func TestColorSchemeAndMemory(t *testing.T) {
	s := &MemoryStore{}
	c, e := NewColorScheme("theme", SchemeSystem, SchemeDark, s)
	if e != nil || c.Resolved() != SchemeDark {
		t.Fatal(c, e)
	}
	c.SetSystem(SchemeLight)
	if c.Resolved() != SchemeLight {
		t.Fatal("system")
	}
	if e = c.Preference.Set(SchemeDark); e != nil {
		t.Fatal(e)
	}
	c.SetSystem(SchemeLight)
	if c.Resolved() != SchemeDark {
		t.Fatal("explicit preference")
	}
	if c.Preference.Snapshot()["theme"] != SchemeDark {
		t.Fatal("snapshot")
	}
	b := []byte("safe")
	s.Save("alias", b)
	b[0] = 'x'
	read, _, _ := s.Load("alias")
	read[0] = 'y'
	read, _, _ = s.Load("alias")
	if string(read) != "safe" {
		t.Fatal("aliased bytes")
	}
}
func TestResolvedColorNotifications(t *testing.T) {
	c, e := NewColorScheme("theme", SchemeSystem, SchemeLight, nil)
	if e != nil {
		t.Fatal(e)
	}
	var got []Scheme
	off := c.Subscribe(func(v Scheme) { got = append(got, v) })
	c.SetSystem(SchemeDark)
	if e = c.Preference.Set(SchemeLight); e != nil {
		t.Fatal(e)
	}
	c.SetSystem(SchemeLight)
	c.SetSystem(SchemeDark)
	if len(got) != 2 || got[0] != SchemeDark || got[1] != SchemeLight {
		t.Fatal(got)
	}
	off()
	c.Preference.Set(SchemeSystem)
	if len(got) != 2 {
		t.Fatal(got)
	}
}
func TestPreferenceReentrantOrdering(t *testing.T) {
	p, e := NewPreference("order", 0, []int{0, 1, 2}, nil)
	if e != nil {
		t.Fatal(e)
	}
	p.Subscribe(func(v int) {
		if v == 1 {
			p.Set(2)
		}
	})
	var got []int
	p.Subscribe(func(v int) { got = append(got, v) })
	p.Set(1)
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatal(got)
	}
}
