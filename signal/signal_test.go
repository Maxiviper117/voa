package signal

import "testing"

func TestDisposalRemovesDynamicSubscriptions(t *testing.T) {
	r := NewRuntime()
	owner, child := r.Scope(), r.Scope()
	a, b, choose := owner.State(1), owner.State(2), owner.State(true)
	d := child.Derived(func(rd Read) int {
		if choose.Get(rd) {
			return a.Get(rd)
		}
		return b.Get(rd)
	})
	runs := 0
	child.Effect(func(rd Read) { _ = d.Get(rd); runs++ })
	choose.Set(false)
	if len(a.b.subs) != 0 || len(b.b.subs) != 1 {
		t.Fatal("dynamic dependencies not rebound")
	}
	r.Batch(func() { b.Set(3); child.Dispose() })
	if runs != 2 || len(b.b.subs) != 0 || len(choose.b.subs) != 0 {
		t.Fatal("disposed subscriptions or queued effect retained")
	}
}
