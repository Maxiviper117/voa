//go:build !android && linux

package platform

/*
#include "window_host.h"
*/
import "C"

import "unsafe"

func imeStyleFixture(data []byte) uint32 {
	return uint32(C.voa_host_ime_style_fixture((*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data))))
}
