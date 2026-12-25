//go:build linux || (windows && amd64)

package platform

/*
#include "native.h"
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/icons"
	"time"
	"unsafe"
)

func draw(c *C.cairo_t, node *Node) {
	s, b := node.Style, node.Bounds
	if clip := node.Clip; clip != nil {
		if clip.W <= 0 || clip.H <= 0 {
			return
		}
		C.cairo_save(c)
		defer C.cairo_restore(c)
		C.cairo_rectangle(c, C.double(clip.X), C.double(clip.Y), C.double(clip.W), C.double(clip.H))
		C.cairo_clip(c)
	}
	if b.W <= 0 || b.H <= 0 {
		return
	}
	if s.RingWidth > 0 {
		rw := s.RingWidth
		C.color(c, C.uint32_t(s.RingColor))
		C.cairo_set_line_width(c, C.double(rw))
		C.roundrect(c, C.double(b.X-rw/2), C.double(b.Y-rw/2), C.double(b.W+rw), C.double(b.H+rw), C.double(s.Radius+rw/2))
		C.cairo_stroke(c)
	}
	if s.BG != 0 {
		C.color(c, C.uint32_t(s.BG))
		C.roundrect(c, C.double(b.X), C.double(b.Y), C.double(b.W), C.double(b.H), C.double(s.Radius))
		C.cairo_fill(c)
	}
	if s.Border {
		C.color(c, C.uint32_t(s.Stroke))
		bw := s.BorderWidth
		if bw <= 0 {
			bw = 1
		}
		C.cairo_set_line_width(c, C.double(bw))
		C.roundrect(c, C.double(b.X+bw/2), C.double(b.Y+bw/2), C.double(b.W-bw), C.double(b.H-bw), C.double(max(0, s.Radius-bw/2)))
		C.cairo_stroke(c)
	}
	if node.Kind == "icon" {
		name := C.CString(node.Label)
		defer C.free(unsafe.Pointer(name))
		size := min(b.W, b.H)
		if svg := icons.SVG(node.Label); svg != "" {
			data := C.CString(svg)
			defer C.free(unsafe.Pointer(data))
			C.svg_draw(c, data, C.int(size), C.double(b.X+(b.W-size)/2), C.double(b.Y+(b.H-size)/2), C.uint32_t(s.FG))
		} else {
			C.icon_path(c, name, C.double(b.X+(b.W-size)/2), C.double(b.Y+(b.H-size)/2), C.double(size), C.uint32_t(s.FG))
		}
		return
	}
	if node.Kind != "box" {
		C.select_font(c, C.bool(s.Mono), C.bool(s.Bold))
		C.cairo_set_font_size(c, C.double(s.Size))
		label := C.CString(node.Label)
		defer C.free(unsafe.Pointer(label))
		var ex C.text_extents
		C.cairo_text_extents(c, label, &ex)
		x := b.X + s.PX
		if node.IsButton() {
			x = b.X + (b.W-float64(ex.width))/2 - float64(ex.x_bearing)
		}
		y := b.Y + (b.H-float64(ex.height))/2 - float64(ex.y_bearing)
		C.color(c, C.uint32_t(s.FG))
		C.cairo_move_to(c, C.double(x), C.double(y))

		if node.Kind == "input" {
			C.cairo_save(c)
			C.cairo_rectangle(c, C.double(b.X+2), C.double(b.Y+2), C.double(b.W-4), C.double(b.H-4))
			C.cairo_clip(c)
		}
		if node.Kind == "input" && node.SelectionStart < node.SelectionEnd {
			letters := []rune(node.Label)
			prefixWidth := func(i int) float64 {
				p := C.CString(string(letters[:max(0, min(i, len(letters)))]))
				var ext C.text_extents
				C.cairo_text_extents(c, p, &ext)
				C.free(unsafe.Pointer(p))
				return float64(ext.x_advance)
			}
			start, end := prefixWidth(node.SelectionStart), prefixWidth(node.SelectionEnd)
			C.color(c, C.uint32_t(namedColor("indigo-200")))
			C.cairo_rectangle(c, C.double(x+min(start, end)), C.double(b.Y+5), C.double(max(0, max(start, end)-min(start, end))), C.double(max(0, b.H-10)))
			C.cairo_fill(c)
			C.color(c, C.uint32_t(s.FG))
		}
		C.cairo_move_to(c, C.double(x), C.double(y))
		C.cairo_show_text(c, label)
		if node.Kind == "input" {
			if node.Caret >= 0 {
				letters := []rune(node.Label)
				i := min(node.Caret, len(letters))
				prefix := C.CString(string(letters[:i]))
				var px C.text_extents
				C.cairo_text_extents(c, prefix, &px)
				C.free(unsafe.Pointer(prefix))
				C.color(c, C.uint32_t(namedColor("indigo-300")))
				C.cairo_rectangle(c, C.double(x+float64(px.x_advance)+1), C.double(b.Y+9), 1.5, C.double(b.H-18))
				C.cairo_fill(c)
			}
			C.cairo_restore(c)
		}

	}
	for _, child := range node.Children {
		draw(c, child)
	}
}

// Present lays out and paints the tree and optionally saves a screenshot.
func (n *Window) Present(root *Node, screenshot string) error {
	if n.cpuPresent != nil || n.vulkan != nil {
		return fmt.Errorf("native surface requires the paired AtlasRenderer")
	}
	defer withScaledStyles(root, n.Metrics().Scale)()
	root.Layout(Rect{X: 0, Y: 0, W: float64(n.Width), H: float64(n.Height)})
	C.color(n.c, 0x020617)
	C.cairo_rectangle(n.c, 0, 0, C.double(n.Width), C.double(n.Height))
	C.cairo_fill(n.c)
	draw(n.c, root)
	C.cairo_surface_flush(n.surface)
	if C.voa_UpdateTexture(n.t, nil, unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), C.cairo_image_surface_get_stride(n.surface)) != 0 {
		return sdlError("upload")
	}
	if C.voa_RenderClear(n.r) != 0 || C.voa_RenderCopy(n.r, n.t, nil, nil) != 0 {
		return sdlError("draw")
	}
	if screenshot != "" {
		shot := C.cairo_image_surface_create(0, C.int(n.Width), C.int(n.Height))
		defer C.cairo_surface_destroy(shot)
		C.cairo_surface_flush(shot)
		if C.voa_read_frame(n.r, C.int(n.Width), C.int(n.Height), pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(shot)), C.cairo_image_surface_get_stride(shot)) != 0 {
			return sdlError("read rendered pixels")
		}
		C.cairo_surface_mark_dirty(shot)
		path := C.CString(screenshot)
		defer C.free(unsafe.Pointer(path))
		if C.cairo_surface_write_to_png(shot, path) != 0 {
			return fmt.Errorf("unable to save screenshot")
		}
	}
	if C.voa_present(n.r) != 0 {
		return sdlError("present")
	}
	return nil
}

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
	} else if C.push_click(n.w, C.int(x), C.int(y)) != 1 {
		return sdlError("enqueue click")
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
	var x, y C.int
	event := int(C.wait_event(&x, &y, C.int(timeout)))
	if event == 2 {
		m := n.Metrics()
		m.Scale = 1
		px, py := m.NativeToLogical(float64(x), float64(y))
		return event, root.Click(px, py)
	}
	return event, false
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
	return C.GoString(C.renderer_name(n.r)), C.GoString(C.device_name(n.r))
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
	if n.cpuPresent != nil || n.vulkan != nil {
		return FrameStats{}, fmt.Errorf("native surface requires the paired AtlasRenderer")
	}
	defer withScaledStyles(root, n.Metrics().Scale)()
	if n.state != nil {
		n.state.valid = false
	}
	var st FrameStats
	if !full && len(dirty) == 0 {
		return st, nil
	}
	if full {
		start := time.Now()
		root.Layout(Rect{X: 0, Y: 0, W: float64(n.Width), H: float64(n.Height)})
		st.Layout = time.Since(start)
		start = time.Now()
		C.color(n.c, 0x020617)
		C.cairo_rectangle(n.c, 0, 0, C.double(n.Width), C.double(n.Height))
		C.cairo_fill(n.c)
		draw(n.c, root)
		C.cairo_surface_flush(n.surface)
		st.Paint = time.Since(start)
		st.Nodes = countNodes(root)
		start = time.Now()
		if C.voa_UpdateTexture(n.t, nil, unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), C.cairo_image_surface_get_stride(n.surface)) != 0 {
			return st, sdlError("upload")
		}
		st.Upload = time.Since(start)
		st.Bytes = n.Width * n.Height * 4
	} else {
		for _, d := range dirty {
			b := d.Bounds
			x, y, w, h := int(b.X), int(b.Y), int(b.W), int(b.H)
			if w <= 0 || h <= 0 || x < 0 || y < 0 || x+w > n.Width || y+h > n.Height {
				return st, fmt.Errorf("dirty rectangle outside frame: %+v", b)
			}
			start := time.Now()
			C.cairo_save(n.c)
			C.cairo_rectangle(n.c, C.double(x), C.double(y), C.double(w), C.double(h))
			C.cairo_clip(n.c)
			C.color(n.c, 0x020617)
			C.cairo_rectangle(n.c, C.double(x), C.double(y), C.double(w), C.double(h))
			C.cairo_fill(n.c)
			draw(n.c, d)
			C.cairo_restore(n.c)
			C.cairo_surface_flush(n.surface)
			st.Paint += time.Since(start)
			st.Nodes += countNodes(d)
			start = time.Now()
			stride := int(C.cairo_image_surface_get_stride(n.surface))
			buf := unsafe.Add(unsafe.Pointer(C.cairo_image_surface_get_data(n.surface)), y*stride+x*4)
			rect := C.NativeRect{x: C.int(x), y: C.int(y), w: C.int(w), h: C.int(h)}
			if C.voa_UpdateTexture(n.t, unsafe.Pointer(&rect), buf, C.int(stride)) != 0 {
				return st, sdlError("partial upload")
			}
			st.Upload += time.Since(start)
			st.Bytes += w * h * 4
		}
	}
	start := time.Now()
	if C.voa_RenderClear(n.r) != 0 || C.voa_RenderCopy(n.r, n.t, nil, nil) != 0 {
		return st, sdlError("compose")
	}
	// Persistent texture is copied each frame; no reliance on the invalidated backbuffer.
	if shot != "" {
		target := C.cairo_image_surface_create(0, C.int(n.Width), C.int(n.Height))
		defer C.cairo_surface_destroy(target)
		C.cairo_surface_flush(target)
		if C.voa_read_frame(n.r, C.int(n.Width), C.int(n.Height), pixelFormat, unsafe.Pointer(C.cairo_image_surface_get_data(target)), C.cairo_image_surface_get_stride(target)) != 0 {
			return st, sdlError("read frame")
		}
		C.cairo_surface_mark_dirty(target)
		path := C.CString(shot)
		defer C.free(unsafe.Pointer(path))
		if C.cairo_surface_write_to_png(target, path) != 0 {
			return st, fmt.Errorf("write PNG")
		}
	}
	if C.voa_present(n.r) != 0 {
		return st, sdlError("present")
	}
	st.Present = time.Since(start)
	return st, nil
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
	var x, y, key C.int
	var text [32]C.char
	event := int(C.wait_board(&x, &y, &key, &text[0], C.int(timeout)))
	switch event {
	case 2:
		m := n.Metrics()
		m.Scale = 1
		px, py := m.NativeToLogical(float64(x), float64(y))
		return event, b.BoardRoot().Click(px, py)
	case 4:
		b.Input(C.GoString(&text[0]))
		return event, true
	case 5:
		switch key {
		case 8:
			b.Backspace()
		case 9:
			b.Tab()
		case 1073741904:
			b.MoveCaret(-1)
		case 1073741903:
			b.MoveCaret(1)
		default:
			return event, false
		}
		return event, true
	}
	return event, false
}

// InjectBoard sends synthetic task input through the native event path.
func (n *Window) InjectBoard(b Board, node *Node, txt string, key int) error {
	status := C.int(0)
	want := 0
	if node != nil {
		m := n.Metrics()
		m.Scale = 1
		x, y := m.LogicalToNative(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
		if n.host != nil {
			status = boolInt(n.host.inject(ControlInput{Kind: 2, X: x, Y: y}))
		} else {
			status = C.push_click(n.w, C.int(x), C.int(y))
		}
		want = 2
	} else if txt != "" {
		t := C.CString(txt)
		defer C.free(unsafe.Pointer(t))
		if n.host != nil {
			status = boolInt(n.host.inject(ControlInput{Kind: 4, Text: txt}))
		} else {
			status = C.push_text(n.w, t)
		}
		want = 4
	} else {
		if n.host != nil {
			status = boolInt(n.host.inject(ControlInput{Kind: 5, Key: key}))
		} else {
			status = C.push_key(n.w, C.int(key))
		}
		want = 5
	}
	if status != 1 {
		return sdlError("queue input")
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
