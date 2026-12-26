//go:build android && cgo

package main

/*
#cgo LDFLAGS: -landroid -llog
#include <stdint.h>
#include <stdlib.h>
void voa_app_log(const char *message);
*/
import "C"
import (
	"context"
	"fmt"
	"runtime"
	"runtime/cgo"
	"time"
	"unsafe"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/platform/androiddemo"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidhost"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
)

func log(s string) { p := C.CString(s); defer C.free(unsafe.Pointer(p)); C.voa_app_log(p) }
func host(handle C.uintptr_t) *androidhost.Host {
	return cgo.Handle(handle).Value().(*androidhost.Host)
}
func ok(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

//export voaAppCreate
func voaAppCreate(refresh C.int) C.uintptr_t {
	return C.uintptr_t(cgo.NewHandle(androidhost.New(int(refresh))))
}

//export voaAppRun
func voaAppRun(handle, env, provider C.uintptr_t) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := host(handle)
	fonts := androidfont.SceneFonts{Cache: androidfont.NewCache(androidfont.FromCallback(uintptr(env), uintptr(provider)))}
	painter, e := nativehost.NewCPUPainter(h, fonts)
	if e != nil {
		log(e.Error())
		h.Stop()
		return 0
	}
	p := androiddemo.Program(func(e error) { log(e.Error()) })
	log("running actual Voa app.Program on Android native SurfaceView")
	if e = app.RunHosted(context.Background(), p, h, painter); e != nil {
		log(e.Error())
		return 0
	}
	log("native app stopped")
	return 1
}

//export voaAppAttach
func voaAppAttach(handle C.uintptr_t, epoch C.uint64_t, env, surface C.uintptr_t, w, h C.int, density C.float) C.int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	info := androidsurface.Info{Epoch: uint64(epoch), Width: int(w), Height: int(h), Density: float64(density)}
	if !info.Valid() {
		return 0
	}
	native, e := androidsurface.FromSurface(uintptr(env), uintptr(surface))
	if e != nil {
		log(e.Error())
		return 0
	}
	accepted := host(handle).Attach(info, native)
	if accepted {
		log(fmt.Sprintf("surface %d attached %dx%d @ %.2f", info.Epoch, info.Width, info.Height, info.Density))
	}
	return ok(accepted)
}

//export voaAppDetach
func voaAppDetach(handle C.uintptr_t, epoch C.uint64_t) {
	host(handle).Detach(uint64(epoch))
	log(fmt.Sprintf("surface %d drained", uint64(epoch)))
}

//export voaAppRequestRedraw
func voaAppRequestRedraw(handle C.uintptr_t, epoch C.uint64_t) C.uint64_t {
	ticket, accepted := host(handle).Redraw(uint64(epoch))
	if !accepted {
		return 0
	}
	return C.uint64_t(ticket)
}

//export voaAppAwaitRedraw
func voaAppAwaitRedraw(handle C.uintptr_t, epoch, ticket C.uint64_t) C.int {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return ok(host(handle).WaitRedraw(ctx, uint64(epoch), uint64(ticket)))
}

//export voaAppTouch
func voaAppTouch(handle C.uintptr_t, epoch, id C.uint64_t, kind C.int, x, y C.float) C.int {
	return ok(host(handle).Touch(uint64(epoch), uint64(id), int(kind), float64(x), float64(y)))
}

//export voaAppStop
func voaAppStop(handle C.uintptr_t) { host(handle).Stop() }

//export voaAppDestroy
func voaAppDestroy(handle C.uintptr_t) { cgo.Handle(handle).Delete() }

func main() {}
