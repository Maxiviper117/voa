//go:build !android && (linux || (windows && amd64))

package platform

/*
#include <stdint.h>
*/
import "C"

import "runtime/cgo"

//export voaLiveFrame
func voaLiveFrame(h C.uintptr_t) { cgo.Handle(h).Value().(func())() }
