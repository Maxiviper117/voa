//go:build linux || (windows && amd64)

package platform

/*
#include <stdlib.h>
#include "native.h"
*/
import "C"
import (
	"fmt"
	"github.com/Maxiviper117/voa/internal/scene"
	"strings"
	"unicode/utf8"
	"unsafe"
)

// RequestClipboard executes a correlated, explicitly requested OS clipboard
// operation on the window owner. Completion arrives as ordered ControlInput.
func (w *Window) RequestClipboard(r scene.ClipboardRequest) {
	if r.ID == 0 || w.closed {
		return
	}
	valid := len(r.Text) <= scene.MaxClipboardBytes && utf8.ValidString(r.Text) && !strings.ContainsRune(r.Text, 0)
	if valid && w.host != nil && w.host.clipboard(r) {
		return
	}
	result := ControlInput{Kind: scene.ClipboardResultKind, ClipboardID: r.ID}
	if valid && w.host == nil {
		if r.Write {
			s := C.CString(r.Text)
			result.ClipboardOK = C.voa_clipboard_write(s) != 0
			C.free(unsafe.Pointer(s))
		} else {
			var size C.size_t
			s := C.voa_clipboard_read(&size)
			if s != nil {
				if size <= scene.MaxClipboardBytes {
					result.Text = C.GoStringN(s, C.int(size))
					result.ClipboardOK = utf8.ValidString(result.Text)
				}
				C.SDL_free(unsafe.Pointer(s))
			}
		}
	}
	if w.host != nil {
		if !w.host.inject(result) {
			// The native host has failed/closed, surfaced by its normal pump.
			w.hostErr = fmt.Errorf("clipboard completion queue unavailable")
		}
		return
	}
	// Only the most recent explicit request remains relevant to the focus scope.
	w.clipboardResults = append(w.clipboardResults[:0], result)
}
