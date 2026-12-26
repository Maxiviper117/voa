//go:build !android && !nativeonly && (legacysdl || sdl3gpu) && (linux || (windows && amd64))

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
		display := node.TextPresentation()
		label := C.CString(display.Text)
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
		var letters []rune
		if node.Kind == "input" {
			letters = []rune(display.Text)
		}
		prefixWidth := func(i int) float64 {
			p := C.CString(string(letters[:max(0, min(i, len(letters)))]))
			var ext C.text_extents
			C.cairo_text_extents(c, p, &ext)
			C.free(unsafe.Pointer(p))
			return float64(ext.x_advance)
		}
		if node.Kind == "input" && display.SelectionStart < display.SelectionEnd {
			start, end := prefixWidth(display.SelectionStart), prefixWidth(display.SelectionEnd)
			C.color(c, C.uint32_t(namedColor("indigo-200")))
			C.cairo_rectangle(c, C.double(x+min(start, end)), C.double(b.Y+5), C.double(max(0, max(start, end)-min(start, end))), C.double(max(0, b.H-10)))
			C.cairo_fill(c)
			C.color(c, C.uint32_t(s.FG))
		}
		C.cairo_move_to(c, C.double(x), C.double(y))
		C.cairo_show_text(c, label)
		if node.Kind == "input" {
			if display.PreeditStart < display.PreeditEnd {
				start, end := prefixWidth(display.PreeditStart), prefixWidth(display.PreeditEnd)
				C.color(c, C.uint32_t(namedColor("indigo-600")))
				C.cairo_rectangle(c, C.double(x+min(start, end)), C.double(b.Y+b.H-5), C.double(max(0, max(start, end)-min(start, end))), 1)
				C.cairo_fill(c)
			}
			if display.Caret >= 0 {
				C.color(c, C.uint32_t(namedColor("indigo-300")))
				C.cairo_rectangle(c, C.double(x+prefixWidth(display.Caret)+1), C.double(b.Y+9), 1.5, C.double(max(0, b.H-18)))
				C.cairo_fill(c)
			}

			C.cairo_restore(c)
		}

	}
	for _, child := range node.Children {
		draw(c, child)
	}
}

func (n *Window) presentLegacyTree(root *Node, screenshot string) error {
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

func (n *Window) legacyTreeEvent(root *Node, timeout int) (int, bool) {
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

func (n *Window) legacyBackend() (string, string) {
	return C.GoString(C.renderer_name(n.r)), C.GoString(C.device_name(n.r))
}
func (n *Window) frameLegacyTree(root *Node, full bool, dirty []*Node, shot string) (FrameStats, error) {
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

func (n *Window) legacyBoardEvent(b Board, timeout int) (int, bool) {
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
