package app

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
)

func TestNativePacedSceneBurst(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires SDL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	launch := make(chan struct{})
	prog := fixture()
	prog.Window.Renderer = map[string]ui.Renderer{"auto": ui.Auto, "cpu": ui.CPU, "gpu": ui.GPU}[mode]
	prog.Subscriptions = func(sample) []Subscription { return []Subscription{{Key: "burst", Kind: "burst"}} }
	const publications = 500
	prog.Watch = func(ctx context.Context, _ Subscription, emit func(string) bool) {
		select {
		case <-ctx.Done():
			return
		case <-launch:
		}
		for range publications {
			if !emit("tick") {
				return
			}
		}
	}
	var order []string
	prog.Feature = Reduce[sample, string, None](func(m sample, msg string) transition {
		if msg == "tick" {
			m.Count++
		} else {
			order = append(order, msg)
		}
		return Next[sample, string, None](m)
	})
	prog.View = func(v *View[string], m sample) *ui.Node {
		v.Focus(ui.KeyRef{ID: 1}, 1, func(text string, back bool) string {
			if back {
				return "erase"
			}
			return text
		})
		v.Navigation("tab", "left", "right")
		return ui.Box("p-4", v.Row("row", ui.Text(fmt.Sprintf("Count %d", m.Count), "text-lg")))
	}
	const expected = publications + 6
	var stamps []time.Time
	stage := 0
	var initial time.Time
	idleDraws := 0
	idleProbes := 0
	var burstStart time.Time
	err := runLoop(ctx, prog, nil, 1, func(r *engine.Renderer, _ bool, presented bool) error {
		if r.Displayed.Revision == 0 {
			return nil
		}
		if stage == 0 {
			if initial.IsZero() {
				initial = time.Now()
			}
			if presented {
				idleDraws++
			}
			idleProbes++
			if time.Since(initial) < 180*time.Millisecond {
				return nil
			}
			if idleDraws > 3 {
				return fmt.Errorf("idle window kept drawing: %d", idleDraws)
			}
			if os.Getenv("SDL_VIDEODRIVER") == "dummy" && idleProbes > 16 {
				return fmt.Errorf("idle window kept polling: %d", idleProbes)
			}
			for _, key := range []int{1073741904, 8, 1073741903, 9} {
				if !platform.QueueKey(r.Window, key) {
					return fmt.Errorf("key %d not queued", key)
				}
			}
			if !platform.QueueFixtureText(r.Window) {
				return fmt.Errorf("text not queued")
			}
			close(launch)
			burstStart = time.Now()
			stage = 1
		}
		if stage == 1 {
			if presented {
				stamps = append(stamps, time.Now())
			}
			if r.Displayed.Revision != expected {
				return nil
			}
			// View label must be the final committed scene, not a stale
			// intermediate patch (all native inputs changed revision too).
			found := false
			for _, n := range r.Tree.Nodes {
				if n.Label == "Count 500" {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("final committed label missing")
			}
			if r.Skipped == 0 || len(stamps) >= publications {
				return fmt.Errorf("bursts not coalesced, drawn=%d skipped=%d", len(stamps), r.Skipped)
			}
			if !platform.QueueQuit() {
				return fmt.Errorf("quit not posted")
			}
			t.Logf("idle: draws=%d loop passes=%d; burst: %d revisions, %d presentations, skipped=%d, wall=%v; %s backend", idleDraws, idleProbes, expected, len(stamps), r.Skipped, time.Since(burstStart), mode)
			stage = 2
		}
		return nil
	})
	if err != nil || stage != 2 {
		t.Fatalf("stage %d: %v", stage, err)
	}
	if !reflect.DeepEqual(order, []string{"left", "erase", "right", "tab", "abc"}) {
		t.Fatal("input order lost", order)
	}
}

func TestNativePacedMotionAndCancellation(t *testing.T) {
	mode := os.Getenv("VOA_ACTOR_NATIVE")
	if mode == "" {
		t.Skip("requires SDL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	prog := fixture()
	prog.Window.Renderer = map[string]ui.Renderer{"auto": ui.Auto, "cpu": ui.CPU, "gpu": ui.GPU}[mode]
	prog.View = func(v *View[string], m sample) *ui.Node {
		return ui.Box("p-4", v.Row("row", ui.Text("Motion", "text-lg")))
	}
	stage := 0
	var timestamps []time.Duration
	var lastValue float64
	var cueStart time.Duration
	var cancelStart time.Time
	err := runLoop(ctx, prog, nil, 1, func(r *engine.Renderer, _ bool, presented bool) error {
		if r.Displayed.Revision == 0 {
			return nil
		}
		track := r.Layer("row").X
		if stage == 0 {
			cueStart = r.Engine.Now
			track.Timeline(motion.Cue{After: 120 * time.Millisecond, Target: 50, Duration: 220 * time.Millisecond, Ease: motion.Linear})
			stage = 1
			return nil
		}
		if stage == 1 && presented {
			if r.Engine.Now < cueStart+120*time.Millisecond {
				return fmt.Errorf("future cue rendered an idle frame")
			}
			value := track.Value()
			if value < lastValue {
				return fmt.Errorf("motion regressed: %v < %v", value, lastValue)
			}
			lastValue = value
			timestamps = append(timestamps, r.Engine.Now)
			if !r.Engine.Active() {
				if value != 50 || len(timestamps) < 2 {
					return fmt.Errorf("incomplete animation: %v, %d samples", value, len(timestamps))
				}
				startGap := timestamps[0] - cueStart
				minGap, maxGap := time.Hour, time.Duration(0)
				for i := 1; i < len(timestamps); i++ {
					gap := timestamps[i] - timestamps[i-1]
					minGap, maxGap = min(minGap, gap), max(maxGap, gap)
				}
				t.Logf("cue delay=%v, animation samples=%d start gap min/max=%v/%v, final value=%v", startGap, len(timestamps), minGap, maxGap, value)
				stage = 2
				// Cancel after the owner enters its idle native wait.
				cancelStart = time.Now()
				time.AfterFunc(10*time.Millisecond, cancel)
			}
		}
		return nil
	})
	if err != context.Canceled || stage != 2 {
		t.Fatal(stage, err)
	}
	if elapsed := time.Since(cancelStart); elapsed > time.Second {
		t.Fatal("slow cancellation", elapsed)
	}
	t.Logf("idle cancellation returned in %v (includes 10ms requested delay)", time.Since(cancelStart))
}
