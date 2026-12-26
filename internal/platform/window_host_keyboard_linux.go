//go:build !android && linux

package platform

/*
#include <stdlib.h>
#include "window_host.h"
*/
import "C"
import "unsafe"

func (h *nativeWindowHost) keyFixture(layout, variant, options string) bool {
	l, v, o := C.CString(layout), C.CString(variant), C.CString(options)
	defer C.free(unsafe.Pointer(l))
	defer C.free(unsafe.Pointer(v))
	defer C.free(unsafe.Pointer(o))
	return C.voa_host_key_fixture(h.handle, l, v, o) != 0
}
func (h *nativeWindowHost) keyNamed(name string, state uint16, down bool, timestamp uint32) bool {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return C.voa_host_key_named(h.handle, n, C.uint(state), boolInt(down), C.uint32_t(timestamp)) != 0
}
