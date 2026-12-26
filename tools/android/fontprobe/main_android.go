//go:build android && cgo

package main

/*
#cgo LDFLAGS: -landroid -llog
#include <stdint.h>
#include <stdlib.h>
void voa_font_log(const char *message);
*/
import "C"

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/rendergeo"
)

func log(s string) { p := C.CString(s); defer C.free(unsafe.Pointer(p)); C.voa_font_log(p) }

//export voaFontDraw
func voaFontDraw(env, surface, provider C.uintptr_t, width, height C.int, density C.float) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := draw(uintptr(env), uintptr(surface), uintptr(provider), int(width), int(height), float64(density)); e != nil {
		log(e.Error())
		return 0
	}
	return 1
}
func draw(env, surface, provider uintptr, w, h int, density float64) error {
	info := androidsurface.Info{Epoch: 1, Width: w, Height: h, Density: density}
	if !info.Valid() {
		return fmt.Errorf("invalid probe surface")
	}
	native, e := androidsurface.FromSurface(env, surface)
	if e != nil {
		return e
	}
	var owner androidsurface.Owner
	if !owner.Attach(info, native) {
		return fmt.Errorf("surface attach rejected")
	}
	defer owner.Close()
	cache := androidfont.NewCache(androidfont.FromCallback(env, provider))
	// An isolated native emoji specimen distinguishes actually observed
	// chromatic pixels from mere face capability. Device fonts vary.
	colorProbe, e := ownraster.NewRetainedCanvas(160, 80)
	if e != nil {
		return e
	}
	colorProbe.Begin()
	colorProbe.AddSpans([]ownraster.PixelSpan{{Rect: image.Rect(0, 0, 160, 80), Color: 0xffffff, Alpha: 255}})
	if _, e = cache.Draw(colorProbe, androidfont.Request{Text: "A😀B", Size: 32}, 8, 50, image.Rect(0, 0, 160, 80), 0); e != nil {
		return e
	}
	colorProbe.Render()
	chromatic := 0
	for _, p := range colorProbe.Surface.Pixels {
		if byte(p>>16) != byte(p>>8) || byte(p>>8) != byte(p) {
			chromatic++
		}
	}
	log(fmt.Sprintf("actual native emoji specimen chromatic pixels=%d (0 indicates no observed color)", chromatic))
	renderer, e := rendergeo.NewCPUScene(w, h, androidfont.SceneFonts{Cache: cache})
	if e != nil {
		return e
	}
	presenter := androidsurface.NewPresenter(&owner)
	root, card, input := androidfont.Specimen()
	// Exercise explicit portable system families in the real APK. Axis
	// availability is device-specific: probe it explicitly and report
	// acceptance or rejection rather than claiming a substituted font.
	title := root.Find("Voa / native scene")
	if title != nil {
		title.Style.FontFamily = "serif"
	}
	mono := card.Find("0123456789: AV fi")
	if mono != nil {
		mono.Style.FontFamily = "monospace"
	}
	if sample := card.Find("Native typography"); sample != nil {
		axis := androidfont.Request{Text: sample.Label, Size: float32(sample.Style.Size * density), Bold: sample.Style.Bold, Mono: sample.Style.Mono, Family: "sans-serif", Variations: "wght=550"}
		if _, err := cache.Shape(axis); err == nil {
			sample.Style.FontFamily = axis.Family
			sample.Style.FontVariations = axis.Variations
			log("explicit variable weight probe accepted by native face")
		} else {
			log(fmt.Sprintf("explicit variable weight probe rejected: %v", err))
		}
	}
	if e = renderer.Prepare(root, density); e != nil {
		return e
	}
	poses := []rendergeo.LayerPose{{Node: card, Scale: 1, Opacity: 1}}
	for pass := 0; pass < 3; pass++ {
		if pass > 0 {
			poses[0].X = .25
			poses[0].Y = .75
			poses[0].Logical = true
		}
		stats, e := renderer.Render(poses)
		if e != nil {
			return e
		}
		result, e := presenter.Present(info.Epoch, renderer.Frame().Canvas().Surface, stats.Dirty)
		if e != nil {
			return e
		}
		if !result.Presented {
			return fmt.Errorf("native frame not posted")
		}
		if pass == 2 && result.TransferredPixels != 0 {
			return fmt.Errorf("idle scene copied pixels")
		}
		log(fmt.Sprintf("scene pass=%d physical=%dx%d density=%.2f dirty=%d transferred=%d committed=%s", pass, w, h, density, stats.Pixels, result.TransferredPixels, input.Label))
	}

	return nil
}
func main() {}
