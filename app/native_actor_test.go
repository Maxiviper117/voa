package app

import (
	"context"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
	"os"
	"runtime"
	"testing"
	"time"
)

// TestNativeActor uses a real displayed hit target and the production actor.
// The test owns the render loop to control stalls and observe both queues.
func TestNativeActor(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("set VOA_ACTOR_NATIVE to cpu, gpu or auto")
	}
	backend, ok := map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	if !ok {
		t.Fatal(mode)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, atlas, err := ui.OpenRenderer("Actor stress", 400, 300, backend)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer atlas.Close()
	var r *engine.Renderer
	for _, shutdown := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		pause, resume, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		returned := make(chan struct{}, 2)
		p := fixture()
		tree, id := Tree{}.Mount(Root(), "child")
		p.Initial.Saving = true
		p.Init = []Command{{Key: "save", Kind: "save", Policy: SingleFlight}}
		if shutdown {
			p.Init = append(p.Init, Command{Key: "other", Kind: "other"})
		}
		p.Service = func(c context.Context, r Request) string {
			select {
			case <-release:
			case <-c.Done():
			}
			returned <- struct{}{}
			return "saved"
		}
		p.Scopes = func(sample) Tree { return tree }
		p.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
			switch msg {
			case "stall":
				close(pause)
				select {
				case <-resume:
				case <-ctx.Done():
				}
				tree, id = tree.Dispose(id).Mount(Root(), "child")
			case "saved":
				m.Count++
				m.Saving = false
			case "stale":
				m.Count += 100
			}
			return Next[sample, string, None](m)
		})
		p.View = func(v *View[string], m sample) *ui.Node {
			label := "Saving"
			if !m.Saving {
				label = "Saved"
			}
			return ui.Box("p-4 gap-2",
				v.Action("stall", ui.Button("Pause", "h-10", nil), "stall"),
				v.ActionAt(id, "old", ui.Button("Child", "h-10", nil), "stale"),
				v.Row("row", ui.Box("h-10", ui.Text(label, "text-sm"))))
		}
		a := newActor(ctx, p, 1)
		start, done := make(chan error, 1), make(chan struct{})
		go a.serve(ctx, start, done)
		defer func() { cancel(); <-done }()
		if err := <-start; err != nil {
			t.Fatal(err)
		}
		r = engine.NewRenderer(w, atlas)
		present := func() {
			scene, ok, err := a.mail.After(r.Current.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				if err = r.Apply(scene); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = r.Present(""); err != nil {
				t.Fatal(err)
			}
		}
		present()
		click := func(key string) {
			x, y, ok := r.Displayed.Point(0, key)
			if !ok {
				t.Fatal("missing", key)
			}
			n, err := w.InjectInput(ui.NativeInput{Kind: 2, X: x, Y: y})
			if err != nil {
				t.Fatal(err)
			}
			e, ok := r.Displayed.Event(n)
			if !ok || e.Kind != key || !a.input.Offer(e) {
				t.Fatal(key, e)
			}
		}
		click("stall")
		select {
		case <-pause:
		case <-ctx.Done():
			t.Fatal("actor failed to stall")
		}
		click("old")
		close(release)
		for range p.Init {
			select {
			case <-returned:
			case <-ctx.Done():
				t.Fatal("worker stuck")
			}
		}
		track := r.Layer("row").X
		track.To(60, motion.DefaultSpring)
		positions := map[float64]bool{}
		for i := 1; i <= 20; i++ {
			w.PollInput(0)
			r.Advance(time.Duration(i) * time.Second / 120)
			present()
			positions[track.Value()] = true
			if r.Displayed.Revision != 1 {
				t.Fatal("published during stall")
			}
		}
		if len(positions) < 10 || len(a.jobs.done) != 1 || len(a.input.Events()) != 1 {
			t.Fatal(len(positions), len(a.jobs.done), len(a.input.Events()))
		}
		if !shutdown {
			close(resume)
			for r.Displayed.Revision < 3 && ctx.Err() == nil {
				present()
				w.PollInput(1)
			}
			if ctx.Err() != nil {
				t.Fatal("save starved")
			}
			select {
			case a.jobs.done <- result[string]{id: 1, msg: "saved"}:
			case <-ctx.Done():
				t.Fatal("duplicate blocked")
			}
			for len(a.jobs.done) > 0 && ctx.Err() == nil {
				w.PollInput(1)
			}
		}
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("shutdown left a blocked producer")
		}
		if shutdown {
			if a.revision != 1 || a.model.Count != 0 {
				t.Fatal("late publish", a.revision)
			}
		} else if a.model.Saving || a.model.Count != 1 || a.revision != 3 {
			t.Fatal("stale or duplicate admission", a.model, a.revision)
		}
		t.Logf("%s shutdown=%v positions=%d revision=%d", mode, shutdown, len(positions), a.revision)
	}
}
