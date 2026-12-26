package androidhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidKeyboardContract(t *testing.T) {
	h := New(60)
	defer h.Stop()
	report := map[string]int{}
	need := func(name string, good bool) {
		t.Helper()
		if !good {
			t.Fatal(name)
		}
		report[name] = 1
	}
	h.Attach(info(1), newDrawable())
	key := func(token uint64, code int, char rune, shift, ctrl, repeat bool) bool {
		return h.HardwareKey(1, token, code, char, shift, ctrl, repeat)
	}
	need("PresentationGate", !key(0, 61, 0, false, false, false))
	submit(t, h, 1)
	need("Navigation", key(0, 61, 0, true, false, false) && key(0, 22, 0, false, false, true) && key(0, 66, '\n', false, false, false))
	a, b, c := h.PollControl(0), h.PollControl(0), h.PollControl(0)
	need("Modifiers", a.Kind == 5 && a.Key == 9 && a.Shift && b.Key == 1073741903 && b.Repeat && c.Key == 13)
	need("ControlSpace", key(0, 62, ' ', false, false, false) && h.PollControl(0).Key == 32)
	f := scene.IMEFocus{Session: 1, Generation: 1, Revision: 1, Surrounding: scene.BuildIMESurrounding("é", 1, 1)}
	h.SetIMEFocus(f)
	token := h.IMESnapshot().Token
	need("EditorText", key(0, 33, 'é', false, false, false) && key(0, 29, '😀', false, false, false) && key(0, 62, ' ', false, false, false))
	a, b, c = h.PollControl(0), h.PollControl(0), h.PollControl(0)
	need("SingleUnicodeEvent", a.Kind == 4 && a.Text == "é" && b.Kind == 4 && b.Text == "😀" && c.Text == " " && h.PollControl(0).Kind == 0)
	need("NoDeadOrInvalid", !key(0, 29, rune(-2147483554), false, false, false) && !key(0, 29, 0xd800, false, false, false) && !key(0, 24, 0, false, false, false))
	need("OrderedLanes", h.Touch(1, 1, 7, 2, 2) && h.Touch(1, 1, 6, 3, 3) && key(0, 67, 0, false, false, false) && h.EditIME(token, IMECommit, "x", 1, 0) && h.Touch(1, 1, 6, 4, 4) && h.Touch(1, 1, 2, 5, 5))
	need("FIFO", h.PollControl(0).Kind == 7 && h.PollControl(0).Kind == 6 && h.PollControl(0).Key == 8 && h.PollControl(0).Kind == scene.IMEUpdateKind && h.PollControl(0).Kind == 6 && h.PollControl(0).Kind == 2)
	h.ResumeIMEInput()
	token = h.IMESnapshot().Token
	need("Shortcut", key(token, 31, 0, false, true, false) && !key(token, 31, 0, false, true, true) && h.PollControl(0).Key == 'c')
	need("StaleGeneration", key(token, 67, 0, false, false, false))
	f.Generation = 2
	h.SetIMEFocus(f)
	need("RetiredConnection", !key(token, 67, 0, false, false, false) && h.PollControl(0).Kind == 0)
	// Space admitted before a new focus is presented is classified at delivery.
	h.SetIMEFocus(scene.IMEFocus{})
	need("SpaceAfterFocus", key(0, 62, ' ', false, false, false))
	f.Generation = 3
	h.SetIMEFocus(f)
	need("SpaceAtDelivery", h.PollControl(0).Text == " ")
	need("TouchCancelKeepsKeys", h.Touch(1, 2, 7, 2, 2) && key(0, 22, 0, false, false, false) && h.Touch(1, 2, 11, 2, 2) && h.PollControl(0).Kind == 11 && h.PollControl(0).Key == 1073741903)
	for i := 0; i < inputCapacity; i++ {
		if !key(0, 22, 0, false, false, true) {
			t.Fatal("early overflow", i)
		}
	}
	need("BoundedFIFO", !key(0, 22, 0, false, false, true))
	h.NativeFocusLost()
	need("LostDropsKeys", !key(0, 62, ' ', false, false, false) && h.PollControl(0).Kind == 8 && h.PollControl(0).Kind == 0)
	if dir := os.Getenv("VOA_ANDROID_KEYBOARD_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if err := os.WriteFile(filepath.Join(dir, "android-keyboard.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
