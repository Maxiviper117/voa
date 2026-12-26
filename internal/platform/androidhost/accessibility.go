package androidhost

import (
	"encoding/binary"
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/internal/scene"
)

const maxAccessibleNodes = 128

// VirtualControl describes one Android virtual node. Virtual IDs are distinct
// from actor IDs, never reused even after native surface/focus retirement.
type VirtualControl struct {
	ID   int32
	Node scene.AccessibleNode
}

// AccessibilityState is a detached view of the last native-admitted semantics.
type AccessibilityState struct {
	Epoch, Revision uint64
	Width, Height   int
	Nodes           []VirtualControl
}

type accessibilityLane struct {
	state                        AccessibilityState
	nextID                       int32
	post, acceptedPost           uint64
	nextAction, pending, barrier uint64
	blocked                      bool
	notify                       func()
}

func (h *Host) retireAccessibilityLocked() {
	a := &h.access
	a.state = AccessibilityState{}
	a.acceptedPost = 0
	a.pending, a.barrier = 0, 0
}

// ObserveAccessibility registers a render-owner notification, not a callback
// to invoke from the native UI lane. Android lifecycle independently refreshes.
func (h *Host) ObserveAccessibility(notify func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.access.notify = notify
}

// NativeAccessibilityFocusGained restores admission only after a new frame.
func (h *Host) NativeAccessibilityFocusGained() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || !h.access.blocked {
		return
	}
	h.access.blocked = false
	h.invalidateLocked()
}

// SetAccessibility is called by the render owner after the admitted pixels.
// Never publish a semantic frame across a redraw or retired surface.
func (h *Host) SetAccessibility(f scene.AccessibilityFrame) {
	h.mu.Lock()
	a := &h.access
	if !h.readyLocked() || a.blocked || h.focusLost || f.Revision == 0 || f.Revision < a.state.Revision {
		h.mu.Unlock()
		return
	}
	old := a.state
	next := AccessibilityState{Epoch: h.info.Epoch, Revision: f.Revision, Width: h.info.Width, Height: h.info.Height}
	ids := make(map[uint64]int32, len(old.Nodes))
	if old.Epoch == next.Epoch {
		for _, n := range old.Nodes {
			ids[n.Node.ID] = n.ID
		}
	}
	seen := map[uint64]bool{}
	for _, n := range f.Nodes {
		b := n.Bounds
		if len(next.Nodes) >= maxAccessibleNodes || !n.Valid() || n.ID == 0 || seen[n.ID] || n.Name == "" || len(n.Name) > scene.MaxAccessibleTextBytes || !utf8.ValidString(n.Name) || !(b.X >= 0 && b.Y >= 0 && b.W > 0 && b.H > 0 && b.X+b.W <= float64(next.Width)+.000001 && b.Y+b.H <= float64(next.Height)+.000001) {
			continue
		}
		seen[n.ID] = true
		id := ids[n.ID]
		if id == 0 {
			if a.nextID == math.MaxInt32 {
				continue
			}
			a.nextID++
			id = a.nextID
		}
		next.Nodes = append(next.Nodes, VirtualControl{ID: id, Node: n})
	}
	a.state = next
	a.acceptedPost = a.post
	if a.barrier != 0 && f.Revision >= a.barrier {
		a.barrier = 0
	}
	notify := a.notify
	changed := old.Epoch != next.Epoch || old.Width != next.Width || old.Height != next.Height || !slices.Equal(old.Nodes, next.Nodes)
	h.mu.Unlock()
	if changed && notify != nil {
		notify()
	}
}

func (h *Host) accessibilityReadyLocked() bool {
	a := &h.access
	return h.readyLocked() && !a.blocked && !h.focusLost && a.state.Epoch == h.info.Epoch && a.state.Revision != 0 && a.acceptedPost == a.post
}

// AccessibilitySnapshot returns a detached semantic tree, never stale geometry.
func (h *Host) AccessibilitySnapshot() AccessibilityState {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.accessibilityReadyLocked() {
		return AccessibilityState{}
	}
	out := h.access.state
	out.Nodes = slices.Clone(out.Nodes)
	return out
}

// AccessibilityClick accepts one action on the offered virtual identity and
// exact epoch/revision. It is ordered with pointer, key, IME and clipboard.
func (h *Host) AccessibilityClick(epoch, revision uint64, virtual int32) bool {
	return h.AccessibilityAction(epoch, revision, virtual, scene.AccessibleClick, 0)
}

// AccessibilityAction admits a role-compatible semantic intent on the exact frame.
func (h *Host) AccessibilityAction(epoch, revision uint64, virtual int32, action scene.AccessibleAction, progress float64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &h.access
	if !h.accessibilityReadyLocked() || epoch != a.state.Epoch || revision != a.state.Revision || a.pending != 0 || a.barrier != 0 || h.queueCount >= inputCapacity {
		return false
	}
	for _, n := range a.state.Nodes {
		if n.ID != virtual || !n.Node.Accepts(action, progress) {
			continue
		}
		a.nextAction++
		a.pending = a.nextAction
		h.order++
		e := scene.ControlInput{Kind: scene.AccessibilityClickKind, AccessibilityID: n.Node.ID, AccessibilityRevision: revision, AccessibilitySerial: a.pending, AccessibilityAction: action, AccessibilityProgress: progress, At: time.Now()}
		h.queue[(h.queueHead+h.queueCount)%inputCapacity] = queuedInput{epoch: epoch, order: h.order, input: e}
		h.queueCount++
		h.wake.Notify()
		return true
	}
	return false
}
func (h *Host) accessibilityCurrentLocked(e scene.ControlInput) bool {
	if e.Kind != scene.AccessibilityClickKind {
		return true
	}
	a := &h.access
	if !h.accessibilityReadyLocked() || e.AccessibilityRevision != a.state.Revision || e.AccessibilitySerial != a.pending {
		if e.AccessibilitySerial == a.pending {
			a.pending = 0
		}
		return false
	}
	for _, n := range a.state.Nodes {
		if n.Node.ID == e.AccessibilityID && n.Node.Accepts(e.AccessibilityAction, e.AccessibilityProgress) {
			return true
		}
	}
	a.pending = 0
	return false
}

// CompleteAccessibility acknowledges actor delivery and requires its resulting
// revision to be presented before another accessibility action can be admitted.
func (h *Host) CompleteAccessibility(serial, revision uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &h.access
	if serial == 0 || serial != a.pending {
		return
	}
	a.pending = 0
	if revision > a.state.Revision {
		a.barrier = revision
	}
}

// AccessibilityWire encodes the bounded native semantic snapshot for Java.
// All coordinates are physical pixels; Java converts to local view/screen.
func (h *Host) AccessibilityWire() []byte {
	s := h.AccessibilitySnapshot()
	b := binary.LittleEndian.AppendUint64(nil, s.Epoch)
	b = binary.LittleEndian.AppendUint64(b, s.Revision)
	b = binary.LittleEndian.AppendUint32(b, uint32(s.Width))
	b = binary.LittleEndian.AppendUint32(b, uint32(s.Height))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(s.Nodes)))
	for _, v := range s.Nodes {
		n := v.Node
		r := n.Bounds
		flags := uint32(0)
		if n.Checked {
			flags |= 1
		}
		if n.Disabled {
			flags |= 2
		}
		if n.Mixed {
			flags |= 4
		}
		for _, x := range []uint32{uint32(v.ID), uint32(math.Floor(r.X)), uint32(math.Floor(r.Y)), uint32(min(s.Width, int(math.Ceil(r.X+r.W)))), uint32(min(s.Height, int(math.Ceil(r.Y+r.H)))), flags, uint32(n.Role), uint32(n.Progress), uint32(len(n.Name)), uint32(len(n.Value))} {
			b = binary.LittleEndian.AppendUint32(b, x)
		}
		b = append(b, n.Name...)
		b = append(b, n.Value...)
	}
	return b
}
