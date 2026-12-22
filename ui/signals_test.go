package ui

import "testing"

func TestAtomicDiamondAndBatch(t *testing.T) {
	r := NewRuntime()
	s := r.Scope()
	a, b := s.State(0), s.State(0)
	left := s.Derived(func(rd Read) int { return a.Get(rd) + b.Get(rd) })
	right := s.Derived(func(rd Read) int { return left.Get(rd) * 2 })
	combined := s.Derived(func(rd Read) int { return left.Get(rd) + right.Get(rd) })
	runs := 0
	s.Effect(func(rd Read) {
		runs++
		v := left.Get(rd)
		if right.Get(rd) != 2*v || combined.Get(rd) != 3*v {
			t.Fatal("glitch")
		}
	})
	r.Batch(func() {
		a.Set(2)
		b.Set(4)
		if runs != 1 {
			t.Fatal("effect ran inside batch")
		}
	})
	if runs != 2 || combined.Peek() != 18 {
		t.Fatalf("unexpected batch: %d %d", runs, combined.Peek())
	}
}
func TestDynamicDependenciesAndDispose(t *testing.T) {
	r := NewRuntime()
	s := r.Scope()
	a, b := s.State(1), s.State(2)
	which := s.State(true)
	child := r.Scope()
	selected := child.Derived(func(rd Read) int {
		if which.Get(rd) {
			return a.Get(rd)
		}
		return b.Get(rd)
	})
	n := 0
	last := 0
	child.Effect(func(rd Read) { n++; last = selected.Get(rd) })
	b.Set(3)
	if n != 1 {
		t.Fatal("inactive source notified")
	}
	which.Set(false)
	if n != 2 || last != 3 {
		t.Fatal("did not rebind")
	}
	a.Set(5)
	if n != 2 {
		t.Fatal("stale subscription")
	}
	r.Batch(func() { b.Set(9); child.Dispose() })
	if n != 2 {
		t.Fatal("disposed pending effect ran")
	}
	b.Set(10)
	if n != 2 || len(b.b.subs) != 0 || len(which.b.subs) != 0 {
		t.Fatal("subscription leaked")
	}
}
func TestUtilities(t *testing.T) {
	s, e := ParseClasses("flex-row gap-4 p-6 rounded-2xl bg-slate-900 text-lg font-semibold w-[220px]")
	if e != nil || !s.Row || s.Gap != 16 || s.PX != 24 || s.Radius != 16 || s.W != 220 || s.Size != 18 {
		t.Fatal(s, e)
	}
	if _, e = ParseClasses("unsupported-thing"); e == nil {
		t.Fatal("unsupported classes silently accepted")
	}
}
func TestRetainedLabel(t *testing.T) {
	r := NewRuntime()
	s := r.Scope()
	v := s.State(0)
	d := s.Format(v, String[int])
	label := s.LiveText(d, "text-xl")
	static := Text("static", "font-semibold")
	root := Box("gap-2", label, static)
	p := r.Patches
	v.Set(3)
	if root.Children[0] != label || root.Children[1] != static || label.Label != "3" || r.Patches != p+1 {
		t.Fatal("did not patch in place")
	}
	v.Set(3)
	if r.Patches != p+1 {
		t.Fatal("same value patched")
	}
}
