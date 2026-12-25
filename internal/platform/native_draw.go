//go:build linux || (windows && amd64)

package platform

import (
	"fmt"
	"time"
)

// ClickEvent injects a click at the named button for native integration checks.
func (n *Window) ClickEvent(root *Node, button string) error {
	b := root.Find(button)
	if b == nil || !b.IsButton() {
		return fmt.Errorf("button not found: %s", button)
	}
	m := n.Metrics()
	m.Scale = 1
	x, y := m.LogicalToNative(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2)
	if n.host != nil {
		if !n.host.inject(ControlInput{Kind: 2, X: x, Y: y}) {
			return fmt.Errorf("native click queue failed")
		}
	} else if !n.queueLegacyClick(x, y) {
		return fmt.Errorf("enqueue click failed")
	}
	for limit := time.Now().Add(time.Second); time.Now().Before(limit); {
		event, changed := n.Event(root, 50)
		if event == 2 {
			if !changed {
				return fmt.Errorf("click did not hit")
			}
			return nil
		}
	}
	return fmt.Errorf("click event not received")
}

// Event waits for input and reports the event kind and whether the tree changed.
func (n *Window) Event(root *Node, timeout int) (int, bool) {
	if n.host != nil {
		e := n.pollHost(timeout, false)
		if e.Kind == 2 {
			m := n.Metrics()
			if n.logicalInput {
				e.X *= m.Scale
				e.Y *= m.Scale
			}
			return 2, root.Click(e.X, e.Y)
		}
		if e.Kind == 0 || e.Kind == 1 {
			return e.Kind, false
		}
		return 3, false
	}
	return n.legacyTreeEvent(root, timeout)
}

// FrameStats records drawing costs and transferred bytes for a frame.
type FrameStats struct {
	Layout, Paint, Upload, Present time.Duration
	Bytes                          int
	Nodes                          int
}

// Backend returns the renderer and graphics device names.
func (n *Window) Backend() (string, string) {
	if n.vulkan != nil {
		return "native Vulkan", n.vulkan.Stats().Device
	}
	if n.cpuPresent != nil {
		return n.cpuPresent.target.name(), "native CPU"
	}
	return n.legacyBackend()
}
func countNodes(x *Node) int {
	v := 1
	for _, c := range x.Children {
		v += countNodes(c)
	}
	return v
}

// Frame paints a full frame or the supplied dirty nodes and optionally captures it.
func (n *Window) Frame(root *Node, full bool, dirty []*Node, shot string) (FrameStats, error) {
	if n.host != nil {
		if !full && len(dirty) == 0 && shot == "" {
			return FrameStats{}, nil
		}
		st, e := n.nativeTreeFrame(root, shot)
		return FrameStats{Layout: st.Layout, Paint: st.Prepare, Upload: st.TextureUpload, Present: st.Present, Bytes: st.PresentationBytes + st.UploadBytes + st.GeometryUploadBytes + st.DynamicGeometryBytes, Nodes: countNodes(root)}, e
	}
	return n.frameLegacyTree(root, full, dirty, shot)
}

// Present lays out and paints a native tree through the selected renderer.
func (n *Window) Present(root *Node, shot string) error {
	if n.host != nil {
		_, e := n.nativeTreeFrame(root, shot)
		return e
	}
	return n.presentLegacyTree(root, shot)
}

func (n *Window) nativeTreeFrame(root *Node, shot string) (AtlasStats, error) {
	if n.directAtlas == nil {
		a, e := NewAtlasRenderer(n)
		if e != nil {
			return AtlasStats{}, e
		}
		if n.cpuPresent != nil && !a.OwnCPU() {
			if e = a.UseOwnCPU(); e != nil {
				a.Close()
				return AtlasStats{}, e
			}
		}
		n.directAtlas = a
	}
	// This low-level compatibility API is synchronous, as was its Cairo
	// implementation. Ordinary app.Program uses nonblocking presentation.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		st, e := n.directAtlas.Frame(root, true, shot)
		if e != nil || !st.Deferred {
			return st, e
		}
		if e := PumpPresentationFixture(n); e != nil {
			return st, e
		}
		time.Sleep(time.Millisecond)
	}
	return AtlasStats{}, fmt.Errorf("native frame timed out")
}

// Board defines the task editing operations used by the SDL event adapter.
type Board interface {
	BoardRoot() *Node
	Input(string)
	Backspace()
	Tab()
	MoveCaret(int)
}

// BoardEvent dispatches a native event to the task board and reports any change.
func (n *Window) BoardEvent(b Board, timeout int) (int, bool) {
	if n.host != nil {
		e := n.pollHost(timeout, false)
		switch e.Kind {
		case 2:
			if n.logicalInput {
				e.X *= n.Metrics().Scale
				e.Y *= n.Metrics().Scale
			}
			return 2, b.BoardRoot().Click(e.X, e.Y)
		case 4:
			b.Input(e.Text)
			return 4, true
		case 5:
			switch e.Key {
			case 8:
				b.Backspace()
			case 9:
				b.Tab()
			case 1073741904:
				b.MoveCaret(-1)
			case 1073741903:
				b.MoveCaret(1)
			default:
				return 5, false
			}
			return 5, true
		default:
			if e.Kind > 5 {
				return 3, false
			}
			return e.Kind, false
		}
	}
	return n.legacyBoardEvent(b, timeout)
}

// InjectBoard sends synthetic task input through the native event path.
func (n *Window) InjectBoard(b Board, node *Node, txt string, key int) error {
	status := false
	want := 0
	if node != nil {
		m := n.Metrics()
		m.Scale = 1
		x, y := m.LogicalToNative(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
		if n.host != nil {
			status = n.host.inject(ControlInput{Kind: 2, X: x, Y: y})
		} else {
			status = n.queueLegacyClick(x, y)
		}
		want = 2
	} else if txt != "" {
		if n.host != nil {
			status = n.host.inject(ControlInput{Kind: 4, Text: txt})
		} else {
			status = n.queueLegacyText(txt)
		}
		want = 4
	} else {
		if n.host != nil {
			status = n.host.inject(ControlInput{Kind: 5, Key: key})
		} else {
			status = n.queueLegacyKey(key)
		}
		want = 5
	}
	if !status {
		return fmt.Errorf("queue input failed")
	}
	for until := time.Now().Add(time.Second); time.Now().Before(until); {
		event, changed := n.BoardEvent(b, 50)
		if event == want {
			if !changed {
				return fmt.Errorf("event not handled")
			}
			return nil
		}
	}
	return fmt.Errorf("event timed out")
}
