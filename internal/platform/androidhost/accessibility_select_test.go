package androidhost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/androiddemo"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidAccessibilitySelectWireBounds(t *testing.T) {
	h := New(120)
	defer h.Stop()
	if !h.Attach(info(1), newDrawable()) {
		t.Fatal("attach")
	}
	submit(t, h, 1)
	name := strings.Repeat("n", scene.MaxAccessibleTextBytes)
	value := strings.Repeat("é", scene.MaxAccessibleTextBytes/2)
	makeNode := func(id uint64, role scene.AccessibleRole, name, value string) scene.AccessibleNode {
		return scene.AccessibleNode{AccessibleControl: scene.AccessibleControl{ID: id, Role: role, Name: name, Value: value}, Bounds: scene.Rect{X: 2, Y: 3, W: 20, H: 15}}
	}
	f := scene.AccessibilityFrame{Revision: 1, Nodes: []scene.AccessibleNode{
		makeNode(1000, scene.AccessibleSelectRole, "too long", value+"x"),
		makeNode(1001, scene.AccessibleSelectRole, "invalid bytes", string([]byte{255})),
		makeNode(1002, scene.AccessibleButtonRole, "foreign value", "secret"),
		makeNode(1003, scene.AccessibleSelectRole, name+"x", "short"),
	}}
	for i := 0; i < 129; i++ {
		f.Nodes = append(f.Nodes, makeNode(uint64(i+1), scene.AccessibleSelectRole, name, value))
	}
	h.SetAccessibility(f)
	s := h.AccessibilitySnapshot()
	if len(s.Nodes) != 128 || s.Nodes[0].Node.ID != 1 || s.Nodes[127].Node.ID != 128 {
		t.Fatal("bounds", len(s.Nodes))
	}
	wire := h.AccessibilityWire()
	if len(wire) != 28+128*(40+2*1024) {
		t.Fatal("wire cap", len(wire))
	}
	for i := 0; i < 128; i++ {
		off := 28 + i*(40+2*1024)
		if binary.LittleEndian.Uint32(wire[off+32:]) != 1024 || binary.LittleEndian.Uint32(wire[off+36:]) != 1024 ||
			string(wire[off+40:off+40+1024]) != name || string(wire[off+40+1024:off+40+2048]) != value {
			t.Fatal("wire field", i)
		}
	}
}

func TestAndroidAccessibilitySelectProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	h := New(120)
	d := &imageDrawable{drawable: newDrawable()}
	if !h.Attach(androidsurface.Info{Epoch: 1, Width: 360, Height: 640, Density: 1}, d) {
		t.Fatal("attach")
	}
	p := androiddemo.Program(func(e error) { t.Log(e) })
	p.Initial.Note = "private-test-value"
	p.History = &app.History[androiddemo.Model, androiddemo.Message]{}
	painter, e := nativehost.NewCPUPainter(h, androidfont.SceneFonts{Cache: androidfont.NewCache(fontFixture{})})
	if e != nil {
		t.Fatal(e)
	}
	observed := &observedPainter{CPUPainter: painter, bounds: make(chan targets, 1)}
	done := make(chan error, 1)
	go func() { done <- app.RunHosted(ctx, p, h, observed) }()
	defer func() {
		h.Stop()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(time.Second):
			t.Error("actor stop")
		}
	}()
	find := func(s AccessibilityState, name string) VirtualControl {
		for _, n := range s.Nodes {
			if n.Node.Name == name {
				return n
			}
		}
		return VirtualControl{}
	}
	wait := func(predicate func(AccessibilityState) bool) AccessibilityState {
		t.Helper()
		for {
			s := h.AccessibilitySnapshot()
			h.mu.Lock()
			settled := h.accessibilityReadyLocked() && h.access.state.Revision == s.Revision && h.access.state.Epoch == s.Epoch && h.access.pending == 0 && h.access.barrier == 0
			h.mu.Unlock()
			if settled && predicate(s) {
				return s
			}
			select {
			case <-ctx.Done():
				t.Fatal("select presentation timeout", s)
			case <-time.After(time.Millisecond):
			}
		}
	}
	report := map[string]int{}
	need := func(name string, yes bool) {
		t.Helper()
		if !yes {
			t.Fatal(name)
		}
		report[name] = 1
	}
	closed := wait(func(s AccessibilityState) bool { return s.Epoch == 1 && len(s.Nodes) == 7 })
	trigger := find(closed, "Quality")
	need("Trigger", trigger.ID != 0 && trigger.Node.Role == scene.AccessibleSelectRole && trigger.Node.Value == "Balanced")
	need("PrivateValue", !strings.Contains(string(h.AccessibilityWire()), p.Initial.Note))
	need("WrongAction", !h.AccessibilityAction(1, closed.Revision, trigger.ID, scene.AccessibleSetProgress, 1))
	// Restore a real private editor focus, independent of the accessibility focus.
	var b targets
	select {
	case b = <-observed.bounds:
	case <-ctx.Done():
		t.Fatal("bounds")
	}
	x, y := b.private.X+b.private.W/2, b.private.Y+b.private.H/2
	if !h.Touch(1, 1, 7, x, y) || !h.Touch(1, 1, 2, x, y) {
		t.Fatal("editor touch")
	}
	closed = wait(func(s AccessibilityState) bool {
		return len(s.Nodes) == 7 && s.Revision > closed.Revision && h.IMESnapshot().Active && !h.IMESnapshot().Full
	})
	originalToken := h.IMESnapshot().Token
	trigger = find(closed, "Quality")
	basePixels := d.capture()
	regionChanged := func(a, b []uint32, r scene.Rect) bool {
		for y := max(0, int(math.Floor(r.Y))); y < min(640, int(math.Ceil(r.Y+r.H))); y++ {
			for x := max(0, int(math.Floor(r.X))); x < min(360, int(math.Ceil(r.X+r.W))); x++ {
				if a[y*360+x] != b[y*360+x] {
					return true
				}
			}
		}
		return false
	}
	// Modal focus temporarily displaces the original keyboard editor.
	before := len(p.History.Entries())
	if !h.AccessibilityClick(1, closed.Revision, trigger.ID) {
		t.Fatal("open")
	}
	open := wait(func(s AccessibilityState) bool {
		return len(s.Nodes) == 4 && s.Revision > closed.Revision && !h.IMESnapshot().Active
	})
	balanced, high, low, cancelOption := find(open, "Balanced"), find(open, "High"), find(open, "Low"), find(open, "Cancel")
	need("Options", balanced.Node.Role == scene.AccessibleOptionRole && balanced.Node.Checked && high.Node.Role == scene.AccessibleOptionRole && !high.Node.Checked && low.Node.Role == scene.AccessibleOptionRole && !low.Node.Checked && cancelOption.Node.Role == scene.AccessibleButtonRole)
	need("ModalIsolation", find(open, "Quality").ID == 0 && find(open, "Native switch").ID == 0 && !h.AccessibilityClick(1, open.Revision, trigger.ID))
	need("PopupPixels", regionChanged(basePixels, d.capture(), balanced.Node.Bounds) && len(p.History.Entries()) == before+1)
	need("ClippedBounds", balanced.Node.Bounds.W > 0 && balanced.Node.Bounds.Y >= 0 && low.Node.Bounds.Y+low.Node.Bounds.H <= 640 && cancelOption.Node.Bounds.Y+cancelOption.Node.Bounds.H <= 640)
	need("OptionAction", !h.AccessibilityAction(1, open.Revision, high.ID, scene.AccessibleIncrement, 0))
	// Every accepted option and cancel goes through the actor, including selection
	// of the already-selected item. Never commit a native-side optimistic value.
	verifyModel := func(s AccessibilityState, value string) {
		t.Helper()
		entries := p.History.Entries()
		story, e := p.History.Replay(p, entries[len(entries)-1].Sequence)
		if e != nil {
			t.Fatal(e)
		}
		m := story.Model()
		story.Close()
		if m.Quality != value || m.Note != p.Initial.Note || m.Name != "Voa" || m.Volume != 40 || entries[len(entries)-1].Sequence != s.Revision {
			t.Fatal("select model or receipt", m, s.Revision)
		}
	}
	dismiss := func(s AccessibilityState, id int32, value string) AccessibilityState {
		t.Helper()
		count := len(p.History.Entries())
		if !h.AccessibilityClick(s.Epoch, s.Revision, id) {
			t.Fatal("dismiss rejected", id)
		}
		next := wait(func(n AccessibilityState) bool {
			return len(n.Nodes) == 7 && n.Revision > s.Revision && find(n, "Quality").Node.Value == value && h.IMESnapshot().Active && !h.IMESnapshot().Full
		})
		if len(p.History.Entries()) != count+1 {
			t.Fatal("not one actor commit")
		}
		verifyModel(next, value)
		if h.AccessibilityClick(s.Epoch, next.Revision, id) {
			t.Fatal("retired option accepted")
		}
		return next
	}
	closed2 := dismiss(open, high.ID, "High")
	need("Choose", find(closed2, "Quality").Node.Value == "High" && find(closed2, "Quality").ID != trigger.ID)
	need("FocusRestore", h.IMESnapshot().Active && !h.IMESnapshot().Full && h.IMESnapshot().Token != originalToken)
	need("ChangedValuePixels", regionChanged(basePixels, d.capture(), trigger.Node.Bounds))
	reopen := func(s AccessibilityState) AccessibilityState {
		t.Helper()
		if !h.AccessibilityClick(s.Epoch, s.Revision, find(s, "Quality").ID) {
			t.Fatal("reopen")
		}
		return wait(func(n AccessibilityState) bool {
			return len(n.Nodes) == 4 && n.Revision > s.Revision && !h.IMESnapshot().Active
		})
	}
	second := reopen(closed2)
	selected := find(second, "High")
	need("FreshIds", selected.ID != high.ID && find(second, "Cancel").ID != cancelOption.ID && selected.Node.Checked && !h.AccessibilityClick(1, second.Revision, high.ID))
	need("StaleRevision", !h.AccessibilityClick(1, open.Revision, selected.ID))
	closed3 := dismiss(second, selected.ID, "High")
	need("SelectCurrent", find(closed3, "Quality").Node.Value == "High")
	third := reopen(closed3)
	closed4 := dismiss(third, find(third, "Cancel").ID, "High")
	need("CancelPreserves", find(closed4, "Quality").Node.Value == "High")
	// The retained tree and the next wire retain no editor document content.
	need("PrivacyAfter", !strings.Contains(string(h.AccessibilityWire()), p.Initial.Note) && !h.IMESnapshot().Full && h.IMESnapshot().View.Text == "")
	if dir := os.Getenv("VOA_ANDROID_ACCESS_SELECT_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-access-select.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
