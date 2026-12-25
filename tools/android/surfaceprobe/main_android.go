//go:build android && cgo

// NativeActivity device acceptance fixture for the real Android CPU surface.
// Deliberately not the Voa app runtime: host/input/font integration follows.
package main

/*
#cgo LDFLAGS: -landroid -llog
#include "probe_android.h"
*/
import "C"

import (
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"image"
	"runtime"
	"runtime/cgo"
	"unsafe"
)

type probe struct {
	owner      androidsurface.Owner
	epoch      uint64
	surface    uintptr
	wake       chan struct{}
	redraw     chan chan bool
	stop, done chan struct{}
}

func (p *probe) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(p.done)
	presenter := androidsurface.NewPresenter(&p.owner)
	frame := ownraster.New(1, 1)
	corners := &ownraster.CornerCache{}
	draw := func() bool {
		info, ok := p.owner.Snapshot()
		if !ok {
			return false
		}
		frame.Reset(info.Width, info.Height)
		frame.Clear(0xf4f5f7)
		w, h := float64(info.Width), float64(info.Height)
		// A native visual canary, using Voa's existing ownraster painter.
		// Distinct asymmetric red/green/blue channels catch swapped bytes;
		// rounded geometry and a bottom stripe expose clipping/stride bugs.
		frame.Round(ownraster.Rect{X: w * .09, Y: h * .12, W: w * .82, H: h * .28}, w*.045, 0xed334b, corners)
		frame.Round(ownraster.Rect{X: w * .09, Y: h * .44, W: w * .38, H: h * .28}, w*.04, 0x16975b, corners)
		frame.Round(ownraster.Rect{X: w * .53, Y: h * .44, W: w * .38, H: h * .28}, w*.04, 0x245cec, corners)
		frame.Fill(ownraster.Rect{X: 0, Y: h * .94, W: w, H: h * .06}, 0x312d48)
		presenter.Invalidate()
		result, e := presenter.Present(info.Epoch, frame, nil)
		if e != nil || !result.Presented {
			return false
		}
		C.voa_probe_log_frame(C.uint64_t(info.Epoch), C.int(info.Width*info.Height), C.int(result.TransferredPixels))
		// A tiny real follow-up damage request. Android may expand it when
		// acquiring a different buffer; the presenter logs actual pixels.
		x, y := info.Width/2, info.Height/2
		patch := image.Rect(x, y, min(info.Width, x+max(1, info.Width/32)), min(info.Height, y+max(1, info.Height/32)))
		frame.Fill(ownraster.Rect{X: float64(patch.Min.X), Y: float64(patch.Min.Y), W: float64(patch.Dx()), H: float64(patch.Dy())}, 0xfdbe32)
		result, e = presenter.Present(info.Epoch, frame, []image.Rectangle{patch})
		if e != nil || !result.Presented {
			return false
		}
		C.voa_probe_log_frame(C.uint64_t(info.Epoch), C.int(patch.Dx()*patch.Dy()), C.int(result.TransferredPixels))
		return true
	}
	for {
		select {
		case <-p.stop:
			return
		case <-p.wake:
			draw()
		case ack := <-p.redraw:
			ack <- draw()
		}
	}
}

//export ANativeActivity_onCreate
func ANativeActivity_onCreate(activity *C.ANativeActivity, saved unsafe.Pointer, size C.size_t) {
	C.voa_probe_setup(activity)
}

//export voaProbeCreate
func voaProbeCreate() C.uintptr_t {
	p := &probe{wake: make(chan struct{}, 1), redraw: make(chan chan bool), stop: make(chan struct{}), done: make(chan struct{})}
	go p.loop()
	return C.uintptr_t(cgo.NewHandle(p))
}
func from(h C.uintptr_t) *probe { return cgo.Handle(h).Value().(*probe) }

//export voaProbeAttach
func voaProbeAttach(h C.uintptr_t, window C.uintptr_t, width, height C.int, density C.double) C.int {
	p := from(h)
	if p.epoch == ^uint64(0) {
		return 0
	}
	epoch := p.epoch + 1
	info := androidsurface.Info{Epoch: epoch, Width: int(width), Height: int(height), Density: float64(density)}
	if !info.Valid() {
		if p.epoch != 0 {
			p.owner.DetachAndWait(p.epoch)
		}
		p.surface = 0
		return 0
	}
	// The NativeActivity callback gives a borrowed ANativeWindow.
	ref, e := androidsurface.RetainWindow(uintptr(window))
	if e != nil || !p.owner.Attach(info, ref) {
		return 0
	}
	p.epoch, p.surface = epoch, uintptr(window)
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return 1
}

//export voaProbeRedraw
func voaProbeRedraw(h C.uintptr_t) C.int {
	p := from(h)
	ack := make(chan bool, 1)
	p.redraw <- ack
	if <-ack {
		return 1
	}
	return 0
}

//export voaProbeDetach
func voaProbeDetach(h C.uintptr_t, window C.uintptr_t) {
	p := from(h)
	if p.surface == uintptr(window) {
		p.owner.DetachAndWait(p.epoch)
		p.surface = 0
	}
}

//export voaProbeDestroy
func voaProbeDestroy(h C.uintptr_t) {
	p := from(h)
	p.owner.Close()
	close(p.stop)
	<-p.done
	cgo.Handle(h).Delete()
}
func main() {}
