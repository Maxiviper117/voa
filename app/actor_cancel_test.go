package app

import (
	"context"
	"errors"
	"testing"
)

// A parent cancellation closes Done before every derived worker context has
// observed it. Model that propagation window deterministically instead of
// relying on a scheduler race in TestNativeActor.
func TestActorParentCancellationBeforeWorkerPropagation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := fixture()
	p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
		cancel()
		m.Count++
		return Next[sample, string, None](m)
	})
	a := newActor(ctx, p, 1)
	defer a.close()
	if err := a.transition("", true, false); err != nil {
		t.Fatal(err)
	}
	// Delay observation by the scheduler until the transition returns.
	original := a.jobs.ctx
	a.jobs.ctx = context.WithoutCancel(original)
	defer func() { a.jobs.ctx = original }()
	err := a.transition("saved", false, false)
	if !errors.Is(err, context.Canceled) || a.revision != 1 || a.model.Count != 0 || a.mail.Pending(1) {
		t.Fatalf("canceled parent published: err=%v revision=%d model=%+v", err, a.revision, a.model)
	}
}
