package main

import (
	"context"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/demo/organisms"
	"github.com/Maxiviper117/voa/ui"
)

func TestEditing(t *testing.T) {
	p := tasks(1200)
	m := p.Initial
	for _, e := range []message{{kind: tab}, {kind: tab}, {kind: left}, {kind: insert, text: "λ"}, {kind: right}, {kind: erase}} {
		m = update(m, e).Model()
	}
	if m.focus != 2 || m.rows[1].title != "Add retained native view treλ" || p.Initial.rows[1].title != organisms.TaskTitle(2) {
		t.Fatal(m.rows[1])
	}
	m = update(m, message{kind: openOnly}).Model()
	m = update(m, message{kind: toggle, id: 2}).Model()
	if m.focus != 0 || !m.rows[1].done {
		t.Fatal("filtered focus")
	}
	m = update(m, message{kind: next}).Model()
	if m.offset != 10 {
		t.Fatal(m.offset)
	}
}

func BenchmarkProgramEdit(b *testing.B) {
	p := tasks(1200)
	s, err := app.NewStory(p)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	if err = s.Send(message{kind: focus, id: 3}); err != nil {
		b.Fatal(err)
	}
	edits := []message{{kind: insert, text: "x"}, {kind: erase}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err = s.Send(edits[i%2]); err != nil {
			b.Fatal(err)
		}
	}
}

func TestProgramLatency(t *testing.T) {
	if os.Getenv("VOA_TASK_NATIVE") == "" {
		t.Skip("set VOA_TASK_NATIVE=1")
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	p := tasks(1200)
	p.Window.Renderer = ui.CPU
	s, err := app.NewStory(p)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Log("live Go heap delta", int64(after.HeapAlloc)-int64(before.HeapAlloc))
	s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	steps := []app.Interaction{{Click: "task-3/focus"}}
	for range 50 {
		steps = append(steps, app.Interaction{Text: "x"}, app.Interaction{Key: 8})
	}
	steps = append(steps, app.Interaction{WaitFor: organisms.TaskTitle(3)})
	p.History = &app.History[board, message]{}
	r, err := app.Play(ctx, p, steps...)
	if err != nil {
		t.Fatal(err)
	}
	log := p.History.Entries()
	last := log[len(log)-1]
	t.Log("patches", last.Patches, "selector evaluations", last.Evaluations, "invalidations", last.Invalidations)
	if last.Patches != 100 {
		t.Fatal(last)
	}
	for k, v := range map[string][]time.Duration{"input": r.Input, "draw": r.Render} {
		if len(v) < 100 {
			t.Fatal(k, len(v))
		}
		v = v[len(v)-100:]
		slices.Sort(v)
		t.Log(k, v[49], v[94])
	}
	_, err = app.Play(ctx, p, app.Interaction{Key: 9}, app.Interaction{Key: 1073741904}, app.Interaction{Text: "λ"}, app.Interaction{WaitFor: "Design signals lifecyclλe", Click: "Open only"}, app.Interaction{Click: "task-1/toggle"}, app.Interaction{Click: "Next"}, app.Interaction{WaitFor: "11-20 of 959 tasks"})
	if err != nil {
		t.Fatal(err)
	}
}
