package app

import (
	"github.com/Maxiviper117/voa/signal"
	"testing"
)

func TestStepBranches(t *testing.T) {
	s := Next[int, string, string](2).Issue(Command{Key: "a"}).Emit("a")
	left := s.Issue(Command{Key: "left"}).Emit("left")
	_ = s.Issue(Command{Key: "right"}).Emit("right")
	left.Commands()[0].Key = "mutated"
	left.Outputs()[0] = "mutated"
	if left.Commands()[0].Key != "a" || left.Outputs()[0] != "a" || left.Outputs()[1] != "left" || len(s.Commands()) != 1 {
		t.Fatal("shared mutable step")
	}
}

func TestStageBeforeBatch(t *testing.T) {
	type model struct{ X, Y int }
	p := newProjections[model]()
	defer p.scope.Dispose()
	x := Select(p, func(m model) int { return m.X })
	y := Select(p, func(m model) int { return m.Y })
	calls := 0
	p.scope.Effect(func(r signal.Read) {
		calls++
		if x.Get(r) != y.Get(r) {
			t.Fatal("torn revision")
		}
	})
	commit := p.stage(model{1, 1})
	if calls != 1 {
		t.Fatal("published during staging")
	}
	commit()
	p.stage(model{1, 1})()
	if calls != 2 {
		t.Fatal(calls)
	}
}
