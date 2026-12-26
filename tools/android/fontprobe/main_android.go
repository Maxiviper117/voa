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
	canvas, e := ownraster.NewRetainedCanvas(w, h)
	if e != nil {
		return e
	}
	cache := androidfont.NewCache(androidfont.FromCallback(env, provider))
	presenter := androidsurface.NewPresenter(&owner)
	bounds := image.Rect(0, 0, w, h)
	// Asymmetric test strings expose fallback, shaping, bidi and UTF-16/JNI
	// transfer failures. This is a glyph-mask probe, not a full framework UI.
	lines := []struct {
		text       string
		size       float32
		bold, mono bool
	}{
		{"Voa / native typography", 24, true, false},
		{"office  •  café  •  ação", 18, false, false},
		{"العربية  •  שלום", 21, false, false},
		{"日本語  •  देवनागरी", 21, false, false},
		{"A😀B  •  e\u0301", 20, false, false},
		{"0123456789: AV fi", 17, false, true},
	}
	for pass := 0; pass < 2; pass++ {
		canvas.Begin()
		canvas.AddSpans([]ownraster.PixelSpan{{Rect: bounds, Color: 0xf5f5f8, Alpha: 255}})
		y := 20 * density
		glyphs, faces, carets := 0, map[uint32]bool{}, 0
		for _, line := range lines {
			r := androidfont.Request{Text: line.text, Size: line.size * float32(density), Bold: line.bold, Mono: line.mono}
			run, e := cache.Shape(r)
			if e != nil {
				return e
			}
			y += run.Ascent + 8*density
			if y+run.Descent > float64(h) {
				break
			}
			x := 20 * density
			if pass == 1 {
				x += .25
			} // new subpixel phase; unchanged run and faces.
			run, e = cache.Draw(canvas, r, x, y, bounds, 0x182038)
			if e != nil {
				return e
			}
			for _, g := range run.Glyphs {
				faces[g.Face] = true
			}
			glyphs += len(run.Glyphs)
			carets += len(run.Carets)
			y += run.Descent + 12*density
		}
		stats := canvas.Render()
		result, e := presenter.Present(info.Epoch, canvas.Surface, stats.Dirty)
		if e != nil {
			return e
		}
		if !result.Presented {
			return fmt.Errorf("native frame not posted")
		}
		log(fmt.Sprintf("pass=%d glyphs=%d faces=%d carets=%d dirty=%d transferred=%d", pass, glyphs, len(faces), carets, stats.Pixels, result.TransferredPixels))
	}
	return nil
}
func main() {}
