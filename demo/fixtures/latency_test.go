package fixtures

import (
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/ui"
	"github.com/Maxiviper117/voa/unified"
)

func BenchmarkSignalEdit(b *testing.B) {
	a := sizedDriver(&unified.Mailbox{}, 1200)
	defer a.Close()
	a.Board.SetFocus(3)
	if err := a.Publish(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			a.Board.Input("x")
		} else {
			a.Board.Backspace()
		}
		if err := a.Publish(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSignalLatency(t *testing.T) {
	if os.Getenv("VOA_TASK_NATIVE") == "" {
		t.Skip("set VOA_TASK_NATIVE=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	a := sizedDriver(&unified.Mailbox{}, 1200)
	defer a.Close()
	if err := a.Publish(); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Log("live Go heap delta", int64(after.HeapAlloc)-int64(before.HeapAlloc))
	w, atlas, err := ui.OpenRenderer("Signal fixture", 1160, 820, ui.CPU)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer atlas.Close()
	r := unified.NewRenderer(w, atlas)
	present := func() time.Duration {
		scene, ok, err := a.Mail.After(r.Current.Revision)
		if err != nil || !ok {
			t.Fatal(err)
		}
		if err = r.Apply(scene); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err = r.Present(""); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	present()
	x, y, ok := r.Displayed.Point(3, "focus")
	if !ok {
		t.Fatal("focus")
	}
	var input, draw []time.Duration
	edits := []ui.NativeInput{{Kind: 4, Text: "x"}, {Kind: 5, Key: 8}}
	updates := a.Board.Updates
	for i := 0; i <= 100; i++ {
		n := ui.NativeInput{Kind: 2, X: x, Y: y}
		if i > 0 {
			n = edits[(i-1)%2]
		}
		start := time.Now()
		actual, err := w.InjectInput(n)
		if err != nil {
			t.Fatal(err)
		}
		e, ok := r.Displayed.Event(actual)
		if !ok {
			t.Fatal("miss")
		}
		e.Seq = uint64(i + 1)
		if ok, reason := a.Handle(e); !ok {
			t.Fatal(reason)
		}
		w.PollInput(8)
		d := present()
		if i > 0 {
			input = append(input, time.Since(start))
			draw = append(draw, d)
		}
	}
	if a.Board.Updates-updates != 100 {
		t.Fatal(a.Board.Updates - updates)
	}
	for k, v := range map[string][]time.Duration{"input": input, "draw": draw} {
		slices.Sort(v)
		t.Log(k, v[49], v[94])
	}
}
