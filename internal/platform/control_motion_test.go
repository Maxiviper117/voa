package platform

import (
	"math"
	"os"
	"runtime"
	"testing"
)

// TestNativeMotionBoundaries verifies the SDL queue, including a motion
// immediately following a non-motion event that must remain on the queue.
func TestNativeMotionBoundaries(t *testing.T) {
	if os.Getenv("VOA_ACTOR_NATIVE") == "" {
		t.Skip("requires native desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, a, err := OpenRenderer("Motion ordering", 320, 240, Auto)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	defer a.Close()
	for w.PollControl(0).Kind != 0 {
	}
	push := func(kind, x int) {
		t.Helper()
		if err := w.queuePointer(kind, float64(x), 60); err != nil {
			t.Fatal(err)
		}
	}
	push(2, 10)
	push(3, 20)
	push(3, 30)
	if !QueueFixtureText(w) {
		t.Fatal("queue text")
	}
	push(3, 40)
	push(3, 50)
	if !QueueKey(w, 27) {
		t.Fatal("queue Escape")
	}
	push(3, 60)
	push(4, 70)
	push(3, 80)
	push(3, 90)
	for i, want := range []ControlInput{{Kind: 7, X: 10}, {Kind: 6, X: 30}, {Kind: 4, Text: "abc"}, {Kind: 6, X: 50}, {Kind: 5, Key: 27}, {Kind: 6, X: 60}, {Kind: 2, X: 70}, {Kind: 6, X: 90}} {
		got := w.PollLatestControl(100)
		if got.Kind != want.Kind || got.Key != want.Key || got.Text != want.Text || math.Abs(got.X-want.X) > 1 {
			t.Fatalf("event %d: got %+v want %+v", i, got, want)
		}
	}
}
