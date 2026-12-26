package androidhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

const acuteMarker = rune(-2147483468) // Android COMBINING_ACCENT | U+00B4

func fakeDeadChar(accent, base rune) rune {
	if accent == '´' {
		switch base {
		case 'e':
			return 'é'
		case 'E':
			return 'É'
		case ' ', '´':
			return '´'
		}
	}
	return 0
}

func TestAndroidDeadKeyContract(t *testing.T) {
	h := New(60)
	defer h.Stop()
	rep := map[string]int{}
	need := func(name string, good bool) {
		t.Helper()
		if !good {
			t.Fatal(name, h.IMESnapshot())
		}
		rep[name] = 1
	}
	h.Attach(info(1), newDrawable())
	submit(t, h, 1)
	key := func(token uint64, dev, code int, r rune, repeat bool) bool {
		return h.HardwareKeyNative(1, token, dev, code, r, false, false, repeat, fakeDeadChar)
	}
	poll := func(want string) bool {
		e := h.PollControl(0)
		return e.Kind == 4 && e.Text == want && h.PollControl(0).Kind == 0
	}
	need("NoUnfocusedMark", !key(0, 1, 75, acuteMarker, false))
	f := scene.IMEFocus{Session: 1, Generation: 1, Revision: 1, Surrounding: scene.BuildIMESurrounding("", 0, 0)}
	h.SetIMEFocus(f)
	need("NoMarkerEvent", key(0, 1, 75, acuteMarker, false) && h.PollControl(0).Kind == 0)
	need("NativeCombination", key(0, 1, 33, 'e', false) && poll("é"))
	need("AtomicFallback", key(0, 1, 75, acuteMarker, false) && key(0, 1, 52, 'x', false) && poll("´x"))
	need("AccentSpace", key(0, 1, 75, acuteMarker, false) && key(0, 1, 62, ' ', false) && poll("´"))
	need("RepeatedMarker", key(0, 1, 75, acuteMarker, false) && key(0, 1, 75, acuteMarker, true) && h.PollControl(0).Kind == 0 && key(0, 1, 75, acuteMarker, false) && poll("´"))
	need("DeviceIsolation", key(0, 1, 75, acuteMarker, false) && key(0, 2, 33, 'e', false) && poll("e"))
	need("NavigationCancels", key(0, 1, 75, acuteMarker, false) && key(0, 1, 21, 0, false) && h.PollControl(0).Key == 1073741904 && key(0, 1, 33, 'e', false) && poll("e"))
	need("TouchCancels", key(0, 1, 75, acuteMarker, false) && h.Touch(1, 1, 7, 1, 1) && h.Touch(1, 1, 2, 1, 1) && h.PollControl(0).Kind == 7 && h.PollControl(0).Kind == 2 && key(0, 1, 33, 'e', false) && poll("e"))
	need("SameSession", key(0, 1, 75, acuteMarker, false))
	f.Generation++
	h.SetIMEFocus(f)
	need("SameEditorRetains", key(0, 1, 33, 'e', false))
	f.Generation++
	h.SetIMEFocus(f)
	need("SameEditorDelivery", poll("é"))
	need("FocusRetiresQueued", key(0, 1, 75, acuteMarker, false) && key(0, 1, 33, 'e', false))
	f.Generation++
	f.Session++
	h.SetIMEFocus(f)
	need("NoCrossFocus", h.PollControl(0).Kind == 0)
	token := h.IMESnapshot().Token
	need("IMEAccent", key(token, 1, 75, acuteMarker, false))
	f.Generation++
	h.SetIMEFocus(f)
	need("IMEConnectionRetired", !key(token, 1, 33, 'e', false) && key(h.IMESnapshot().Token, 1, 33, 'e', false) && poll("e"))
	need("NativeCommitCancels", key(0, 1, 75, acuteMarker, false) && h.EditIME(h.IMESnapshot().Token, IMECommit, "a", 1, 0) && h.PollControl(0).Kind == scene.IMEUpdateKind)
	h.ResumeIMEInput()
	need("NoDuplicateAfterCommit", key(0, 1, 33, 'e', false) && poll("e"))
	need("NativeFailure", key(0, 1, 75, acuteMarker, false) && !h.HardwareKeyNative(1, 0, 1, 33, 'e', false, false, false, func(rune, rune) rune { return -1 }) && key(0, 1, 33, 'e', false) && poll("e"))
	need("SurfaceRetiresAccent", key(0, 1, 75, acuteMarker, false) && h.Resize(info(2), newDrawable()))
	submit(t, h, 2)
	need("NoCrossSurface", h.HardwareKeyNative(2, 0, 1, 33, 'e', false, false, false, fakeDeadChar) && poll("e"))
	if dir := os.Getenv("VOA_ANDROID_DEAD_REPORT"); dir != "" {
		b, _ := json.Marshal(rep)
		if err := os.WriteFile(filepath.Join(dir, "dead-key.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
