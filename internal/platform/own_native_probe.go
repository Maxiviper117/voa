//go:build !android && linux && voa_alloc_probe

package platform

/*
#cgo LDFLAGS: -ldl
#include <stdint.h>
#include <dlfcn.h>
#include <stdlib.h>
typedef struct {uint64_t mallocs,callocs,reallocs,aligned,frees;} ProbeCounts;
typedef void (*Start)(void);
typedef ProbeCounts (*Stop)(void);
static Start start;
static Stop stop;
static int prepare_probe(void) {
 start=(Start)dlsym(RTLD_DEFAULT,"voa_probe_start");
 stop=(Stop)dlsym(RTLD_DEFAULT,"voa_probe_stop");
 return start&&stop;
}
static void start_probe(void){start();}
static ProbeCounts stop_probe(void){return stop();}
static void probe_positive_control(void) {
 void *(*alloc_fn)(size_t)=dlsym(RTLD_DEFAULT,"malloc");
 void *(*calloc_fn)(size_t,size_t)=dlsym(RTLD_DEFAULT,"calloc");
 void *(*realloc_fn)(void*,size_t)=dlsym(RTLD_DEFAULT,"realloc");
 void (*free_fn)(void*)=dlsym(RTLD_DEFAULT,"free");
 void *p=alloc_fn(64);
 void *q=calloc_fn(4,16);
 p=realloc_fn(p,128);
 ((volatile unsigned char*)p)[0]=7;
 free_fn(p);free_fn(q);
}

*/
import "C"

// OwnNativeCounts reports native allocator calls observed on the render thread.
type OwnNativeCounts struct{ Mallocs, Callocs, Reallocs, Aligned, Frees uint64 }

// PrepareOwnNativeProbe resolves the measurement-only glibc interposer.
func PrepareOwnNativeProbe() bool { return C.prepare_probe() != 0 }

// BeginOwnNativeProbe begins native heap accounting on the locked OS thread.
func BeginOwnNativeProbe() { C.start_probe() }

// EndOwnNativeProbe stops measurements on the locked OS thread.
func EndOwnNativeProbe() OwnNativeCounts {
	c := C.stop_probe()
	return OwnNativeCounts{uint64(c.mallocs), uint64(c.callocs), uint64(c.reallocs), uint64(c.aligned), uint64(c.frees)}
}

// OwnNativeProbePositiveControl exercises the intercepted C allocator entrypoints.
func OwnNativeProbePositiveControl() { C.probe_positive_control() }
