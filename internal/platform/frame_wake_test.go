package platform

import (
	"os"
	"runtime"
	"testing"
	"time"
)

func TestNativeFrameWake(t *testing.T) {
	if os.Getenv("VOA_ACTOR_NATIVE") == "" {
		t.Skip("requires SDL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, a, err := OpenRenderer("Wake test", 320, 240, Auto)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	f := w.NewFrameWake()
	if f.kind == 0 {
		t.Fatal("SDL could not allocate a wake event")
	}
	// Remove startup events so the next wait observes the actual wake.
	for w.PollInput(0).Kind != 0 {
	}
	posted := make(chan time.Time, 1)
	go func() {
		time.Sleep(10 * time.Millisecond)
		// Repeated publication before the queue is consumed is coalesced.
		stamp := time.Now()
		for range 1000 {
			f.Notify()
		}
		posted <- stamp
	}()
	start := time.Now()
	if in := w.PollInput(500); in.Kind == 0 {
		t.Fatal("SDL wait did not wake")
	}
	stamp := <-posted
	for f.queued.Load() {
		if in := w.PollInput(500); in.Kind == 0 {
			t.Fatal("SDL wake was not acknowledged")
		}
	}
	// A concurrent producer can race the first consume and post again;
	// drain its advisory events, then verify the producer flag is clear.
	for w.PollInput(0).Kind != 0 {
	}
	if f.queued.Load() {
		t.Fatal("wake notification not rearmed")
	}
	elapsed := time.Since(start)
	if elapsed >= 450*time.Millisecond {
		t.Fatal("wake fell back to polling", elapsed)
	}
	t.Logf("native wait elapsed=%v, producer-to-drain=%v (SDL dummy software, no physical scanout)", elapsed, time.Since(stamp))
	// Wake must not become a control action or swallow an ordered key.
	f.Notify()
	if !QueueKey(w, 9) {
		t.Fatal("failed to inject key")
	}
	if in := w.PollControl(50); in.Kind != 3 {
		t.Fatal("wake decoded as input", in)
	}
	if in := w.PollControl(50); in.Kind != 5 || in.Key != 9 {
		t.Fatal("ordered key lost", in)
	}
	f.Notify()
	if _, err := w.InjectInput(NativeInput{Kind: 5, Key: 9}); err != nil || f.queued.Load() {
		t.Fatal("injection consumed publication wake without rearming", err)
	}
}
