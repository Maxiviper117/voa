package androidhost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/androiddemo"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidAccessibilityContract(t *testing.T) {
	h := New(120)
	defer h.Stop()
	report := map[string]int{}
	need := func(name string, yes bool) {
		t.Helper()
		if !yes {
			t.Fatal(name)
		}
		report[name] = 1
	}
	frame := func(rev uint64, checked, disabled bool) scene.AccessibilityFrame {
		return scene.AccessibilityFrame{Revision: rev, Nodes: []scene.AccessibleNode{{AccessibleControl: scene.AccessibleControl{ID: 42, Name: "Native switch", Checked: checked, Disabled: disabled}, Bounds: scene.Rect{X: 2, Y: 3, W: 40, H: 15}}}}
	}
	need("Attach", h.Attach(info(1), newDrawable()))
	h.SetAccessibility(frame(1, true, false))
	need("BeforePresent", len(h.AccessibilitySnapshot().Nodes) == 0 && !h.AccessibilityClick(1, 1, 1))
	submit(t, h, 1)
	h.SetAccessibility(frame(1, true, false))
	a := h.AccessibilitySnapshot()
	need("Presented", a.Epoch == 1 && a.Revision == 1 && len(a.Nodes) == 1 && a.Nodes[0].Node.Checked && a.Nodes[0].Node.Name == "Native switch")
	id := a.Nodes[0].ID
	a.Nodes[0].Node.Name = "mutation"
	need("Detached", h.AccessibilitySnapshot().Nodes[0].Node.Name == "Native switch")
	wire := h.AccessibilityWire()
	need("Wire", len(wire) == 28+36+len("Native switch") && binary.LittleEndian.Uint32(wire[28:]) == uint32(id) && string(wire[64:]) == "Native switch")
	need("Exact", !h.AccessibilityClick(1, 0, id) && !h.AccessibilityClick(2, 1, id) && !h.AccessibilityClick(1, 1, id+1))
	need("OneFlight", h.AccessibilityClick(1, 1, id) && !h.AccessibilityClick(1, 1, id))
	e := h.PollControl(0)
	need("ActorIntent", e.Kind == scene.AccessibilityClickKind && e.AccessibilityID == 42 && e.AccessibilityRevision == 1 && e.AccessibilitySerial != 0 && e.PointerID == 0)
	h.CompleteAccessibility(e.AccessibilitySerial, 2)
	need("Barrier", !h.AccessibilityClick(1, 1, id))
	submit2 := func(epoch uint64) { h.Redraw(epoch); submit(t, h, epoch) }
	submit2(1)
	need("PostGap", len(h.AccessibilitySnapshot().Nodes) == 0)
	h.SetAccessibility(frame(2, false, false))
	a = h.AccessibilitySnapshot()
	need("Receipt", a.Revision == 2 && a.Nodes[0].ID == id && !a.Nodes[0].Node.Checked)
	need("StaleRevision", !h.AccessibilityClick(1, 1, id) && h.AccessibilityClick(1, 2, id))
	// An earlier ordered control or model update invalidates a queued action.
	submit2(1)
	h.SetAccessibility(frame(3, true, true))
	need("QueuedStale", h.PollControl(0).Kind == 0 && !h.AccessibilityClick(1, 3, id))
	need("Disabled", h.AccessibilitySnapshot().Nodes[0].Node.Disabled)
	h.NativeFocusLost()
	need("FocusRetired", len(h.AccessibilitySnapshot().Nodes) == 0 && !h.AccessibilityClick(1, 3, id))
	need("FocusEvent", h.PollControl(0).Kind == 8)
	h.NativeAccessibilityFocusGained()
	submit(t, h, 1)
	h.SetAccessibility(frame(4, true, false))
	b := h.AccessibilitySnapshot()
	need("FocusNewID", len(b.Nodes) == 1 && b.Nodes[0].ID != id && !h.AccessibilityClick(1, 4, id))
	id = b.Nodes[0].ID
	need("QueueBeforeResize", h.AccessibilityClick(1, 4, id))
	need("Resize", h.Resize(info(2), newDrawable()) && len(h.AccessibilitySnapshot().Nodes) == 0)
	submit(t, h, 2)
	h.SetAccessibility(frame(4, true, false))
	b = h.AccessibilitySnapshot()
	need("RetiredQueue", h.PollControl(0).Kind == 0)
	need("EpochNewID", b.Epoch == 2 && b.Nodes[0].ID != id && !h.AccessibilityClick(1, 4, id) && !h.AccessibilityClick(2, 4, id))
	// A clipped or invalid frame cannot publish a foreign/offscreen target.
	f := frame(5, false, false)
	f.Nodes[0].Bounds.X = 100
	h.SetAccessibility(f)
	need("InvalidBounds", len(h.AccessibilitySnapshot().Nodes) == 0)
	h.Detach(2)
	need("Detach", len(h.AccessibilitySnapshot().Nodes) == 0)
	if dir := os.Getenv("VOA_ANDROID_ACCESS_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-access.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestAndroidAccessibilityProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	h := New(120)
	d := &imageDrawable{drawable: newDrawable()}
	if !h.Attach(androidsurface.Info{Epoch: 1, Width: 720, Height: 1280, Density: 2}, d) {
		t.Fatal("attach")
	}
	p := androiddemo.Program(func(e error) { t.Log(e) })
	p.History = &app.History[androiddemo.Model, androiddemo.Message]{}
	painter, e := nativehost.NewCPUPainter(h, androidfont.SceneFonts{Cache: androidfont.NewCache(fontFixture{})})
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- app.RunHosted(ctx, p, h, painter) }()
	defer func() {
		h.Stop()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(time.Second):
			t.Error("stop timeout")
		}
	}()
	wait := func(predicate func(AccessibilityState) bool) AccessibilityState {
		t.Helper()
		for {
			s := h.AccessibilitySnapshot()
			// Presentation and actor acknowledgement may be observed on different
			// turns. A snapshot alone does not grant another in-flight action.
			h.mu.Lock()
			settled := h.accessibilityReadyLocked() && h.access.state.Revision == s.Revision && h.access.state.Epoch == s.Epoch && h.access.pending == 0 && h.access.barrier == 0
			h.mu.Unlock()
			if settled && predicate(s) {
				return s
			}
			select {
			case <-ctx.Done():
				t.Fatal("semantic receipt timeout", s)
			case <-time.After(time.Millisecond):
			}
		}
	}
	first := wait(func(s AccessibilityState) bool { return s.Epoch == 1 && len(s.Nodes) == 3 })
	n := first.Nodes[0]
	if !n.Node.Checked || n.Node.Name != "Native switch" || n.Node.Bounds.W <= 0 || n.Node.Bounds.Y < 20 || n.Node.Bounds.X+n.Node.Bounds.W > 720 {
		t.Fatal(first)
	}
	before := d.capture()
	if !h.AccessibilityClick(1, first.Revision, n.ID) {
		t.Fatal("actor admission")
	}
	second := wait(func(s AccessibilityState) bool {
		return len(s.Nodes) == 3 && s.Revision > first.Revision && !s.Nodes[0].Node.Checked
	})
	if second.Nodes[0].ID != n.ID || h.AccessibilityClick(1, first.Revision, n.ID) || h.IMESnapshot().Active {
		t.Fatal("stale or focus")
	}
	entries := p.History.Entries()
	if len(entries) == 0 {
		t.Fatal("missing actor commit")
	}
	story, e := p.History.Replay(p, entries[len(entries)-1].Sequence)
	if e != nil {
		t.Fatal(e)
	}
	model := story.Model()
	story.Close()
	if model.Enabled || model.Name != "Voa" || model.Note != "" || model.Count != 0 {
		t.Fatal("unexpected model", model)
	}
	after := d.capture()
	different := false
	for i, v := range before {
		if v != after[i] {
			different = true
			break
		}
	}
	if !different {
		t.Fatal("semantic receipt without new pixels")
	}
	d2 := &imageDrawable{drawable: newDrawable()}
	if !h.Resize(androidsurface.Info{Epoch: 2, Width: 360, Height: 640, Density: 1}, d2) {
		t.Fatal("resize")
	}
	third := wait(func(s AccessibilityState) bool { return s.Epoch == 2 && len(s.Nodes) == 3 })
	if third.Nodes[0].ID == n.ID || h.AccessibilityClick(2, third.Revision, n.ID) || third.Nodes[0].Node.Bounds.W >= second.Nodes[0].Node.Bounds.W {
		t.Fatal("epoch/scale", third)
	}
	if !h.AccessibilityClick(2, third.Revision, third.Nodes[0].ID) {
		t.Fatal("new action")
	}
	fourth := wait(func(s AccessibilityState) bool {
		return s.Epoch == 2 && s.Revision > third.Revision && len(s.Nodes) == 3 && s.Nodes[0].Node.Checked
	})
	slider, button := fourth.Nodes[1], fourth.Nodes[2]
	if slider.Node.Role != scene.AccessibleSliderRole || slider.Node.Name != "Volume" || slider.Node.Progress != 40 ||
		button.Node.Role != scene.AccessibleButtonRole || button.Node.Name != "Reset settings" {
		t.Fatal("role or range mismatch", fourth)
	}
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 101} {
		if h.AccessibilityAction(2, fourth.Revision, slider.ID, scene.AccessibleSetProgress, invalid) {
			t.Fatal("invalid progress admitted")
		}
	}
	if h.AccessibilityClick(2, fourth.Revision, slider.ID) || h.AccessibilityAction(2, fourth.Revision, button.ID, scene.AccessibleIncrement, 0) ||
		h.AccessibilityAction(2, fourth.Revision, slider.ID, scene.AccessibleAction(99), 0) {
		t.Fatal("wrong role/action admitted")
	}
	// Model history, semantics and frame all confirm the actual range transition.
	invoke := func(s AccessibilityState, action scene.AccessibleAction, value float64, want int) AccessibilityState {
		t.Helper()
		if !h.AccessibilityAction(s.Epoch, s.Revision, slider.ID, action, value) {
			t.Fatal("action rejected", s, action, value)
		}
		next := wait(func(n AccessibilityState) bool {
			return n.Epoch == 2 && n.Revision > s.Revision && len(n.Nodes) == 3 && n.Nodes[1].Node.Progress == want
		})
		if next.Nodes[1].ID != slider.ID || h.AccessibilityAction(2, s.Revision, slider.ID, action, value) {
			t.Fatal("stale range accepted")
		}
		return next
	}
	rangeBefore := d2.capture()
	fifth := invoke(fourth, scene.AccessibleSetProgress, 87.6, 88)
	if slices.Equal(rangeBefore, d2.capture()) {
		t.Fatal("range changed without pixels")
	}
	sixth := invoke(fifth, scene.AccessibleIncrement, 0, 93)
	seventh := invoke(sixth, scene.AccessibleDecrement, 0, 88)
	if !h.AccessibilityClick(2, seventh.Revision, button.ID) {
		t.Fatal("reset rejected")
	}
	eighth := wait(func(s AccessibilityState) bool {
		return s.Epoch == 2 && s.Revision > seventh.Revision && len(s.Nodes) == 3 && s.Nodes[1].Node.Progress == 40
	})
	_ = eighth
	entries = p.History.Entries()
	story, e = p.History.Replay(p, entries[len(entries)-1].Sequence)
	if e != nil {
		t.Fatal(e)
	}
	model = story.Model()
	story.Close()
	if model.Count != 1 || model.Volume != 40 || !model.Enabled || model.Note != "" || model.Name != "Voa" {
		t.Fatal("reset actor model", model)
	}

	if dir := os.Getenv("VOA_ANDROID_ACCESS_APP_REPORT"); dir != "" {
		report := map[string]int{"Discoverable": 1, "Actor": 1, "Checked": 1, "Pixels": 1, "StableID": 1, "Private": 1, "Stale": 1, "Resize": 1, "Scale": 1, "NewAction": 1, "Roles": 1, "Range": 1, "Increment": 1, "Decrement": 1, "Reset": 1, "Invalid": 1}
		b, _ := json.Marshal(report)
		if e = os.WriteFile(filepath.Join(dir, "android-access-app.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
