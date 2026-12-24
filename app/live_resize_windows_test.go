//go:build windows && amd64

package app

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/platform"
	engine "github.com/Maxiviper117/voa/internal/render"
	"github.com/Maxiviper117/voa/motion"
	"github.com/Maxiviper117/voa/ui"
)

// Run only on an interactive Windows desktop. SC_SIZE enters Win32's actual
// sizing modal loop on the SDL owner. Posted messages target only the test
// window; no global SendInput, and no ordinary app loop frames are permitted
// until the modal command returns.
func TestWindowsLiveResizeModal(t *testing.T) {
	mode := os.Getenv("VOA_WINDOWS_MODAL")
	if mode == "" {
		t.Skip("set VOA_WINDOWS_MODAL=cpu or gpu on an interactive Windows desktop")
	}
	user32 := syscall.NewLazyDLL("user32.dll")
	findWindow := user32.NewProc("FindWindowW")
	sendMessage := user32.NewProc("SendMessageW")
	postMessage := user32.NewProc("PostMessageW")
	setWindowPos := user32.NewProc("SetWindowPos")
	const (
		wmSysCommand      = 0x112
		scSizeBottomRight = 0xf008
		wmCancelMode      = 0x1f
		wmKeyDown         = 0x100
		vkEscape          = 0x1b
		wmKeyUp           = 0x101
		windowPosFlags    = 0x4000 | 0x2 | 0x4 | 0x10 // ASYNCWINDOWPOS | NOMOVE | NOZORDER | NOACTIVATE
	)
	p := fixture()
	p.Window.Title = fmt.Sprintf("Voa live resize modal acceptance %d", os.Getpid())
	p.Window.Renderer = map[string]ui.Renderer{"cpu": ui.CPU, "gpu": ui.GPU, "auto": ui.Auto}[mode]
	p.Window.Width, p.Window.Height = 500, 360
	p.View = func(v *View[string], _ sample) *ui.Node {
		return ui.Box("bg-white", v.Row("moving", ui.Text("Windows native modal resize", "h-10 text-lg text-zinc-950")))
	}
	title, e := syscall.UTF16PtrFromString(p.Window.Title)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	play := &playback{steps: []Interaction{{WaitFor: "never matches; probe owns termination"}}}
	tested := false
	err := runLoop(ctx, p, play, 4, func(r *engine.Renderer, _ bool, presented bool) error {
		if !presented || r.Displayed.Revision == 0 || tested {
			return nil
		}
		tested = true
		hwnd, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(title)))
		if hwnd == 0 {
			return fmt.Errorf("test HWND not found")
		}
		beforeFrames, beforeWidth := len(play.report.Render), r.Window.Width
		r.Layer("moving").X.To(100, motion.DefaultSpring)
		posted := make(chan int, 1)
		go func() {
			// Allow native sizing mode to start; keep posting asynchronous
			// resizes until the loop is deliberately terminated.
			time.Sleep(200 * time.Millisecond)
			ok := 0
			for i := 0; i < 12; i++ {
				ret, _, _ := setWindowPos.Call(hwnd, 0, 0, 0, uintptr(620+i*13), uintptr(460+i*8), windowPosFlags)
				if ret != 0 {
					ok++
				}
				time.Sleep(45 * time.Millisecond)
			}
			// Exit only the target window's modal operation.
			postMessage.Call(hwnd, wmCancelMode, 0, 0)
			postMessage.Call(hwnd, wmKeyDown, vkEscape, 0)
			postMessage.Call(hwnd, wmKeyUp, vkEscape, 0)
			posted <- ok
		}()
		start := time.Now()
		sendMessage.Call(hwnd, wmSysCommand, scSizeBottomRight, 0)
		elapsed := time.Since(start)
		// Owner is still in the same probe: no outer-loop frame can have
		// occurred after the system command.
		frames := len(play.report.Render) - beforeFrames
		width := r.Window.Width
		pose := r.Layer("moving").X.Value()
		select {
		case n := <-posted:
			t.Logf("SC_SIZE returned after %s; posted %d changes; %d callback frames; width %d -> %d; motion %.2f", elapsed, n, frames, beforeWidth, width, pose)
		case <-ctx.Done():
			return ctx.Err()
		}
		if elapsed < 300*time.Millisecond || frames < 3 || width == beforeWidth || pose < 10 {
			return fmt.Errorf("interactive sizing did not produce sufficient callback frames before release: %s, frames=%d width=%d pose=%.2f", elapsed, frames, width, pose)
		}
		if !platform.QueueQuit() {
			return fmt.Errorf("quit")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !tested {
		t.Fatal("modal acceptance did not run")
	}
}
