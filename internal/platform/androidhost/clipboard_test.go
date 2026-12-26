package androidhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidClipboardContract(t *testing.T) {
	report := map[string]int{}
	h := New(60)
	defer h.Stop()
	h.Attach(info(1), newDrawable())
	submit(t, h, 1)
	f := scene.IMEFocus{Session: 7, Generation: 9, Revision: 1, Surrounding: scene.BuildIMESurrounding("A😀BC", 4, 4)}
	h.SetIMEFocus(f)
	token := h.IMESnapshot().Token
	notifications := 0
	h.ObserveClipboard(func() { notifications++; _ = h.IMESnapshot() }) // no lock across callback
	if h.ClipboardAction(token-1, 'x') || !h.Touch(1, 1, 7, 20, 20) || !h.ClipboardAction(token, 'x') || !h.Touch(1, 1, 2, 20, 20) {
		t.Fatal("admission")
	}
	d, key, u := h.PollControl(0), h.PollControl(0), h.PollControl(0)
	if d.Kind != 7 || key.Kind != 5 || key.Key != 'x' || !key.Ctrl || u.Kind != 2 {
		t.Fatal("native FIFO", d, key, u)
	}
	report["OrderedAdmission"] = 1
	h.RequestClipboard(scene.ClipboardRequest{ID: 1, Write: true, Text: "😀"})
	r, ok := h.TakeClipboardRequest()
	if !ok || notifications != 1 || r.ID != 1 || r.Text != "😀" || !r.Write {
		t.Fatal("copy request", r, ok)
	}
	report["NativeTake"] = 1
	if _, ok = h.TakeClipboardRequest(); ok || h.CompleteClipboard(2, true, "") || !h.CompleteClipboard(1, true, "not returned") || h.CompleteClipboard(1, true, "") {
		t.Fatal("one shot correlation")
	}
	report["ExactID"] = 1
	e := h.PollControl(0)
	if e.Kind != scene.ClipboardResultKind || !e.ClipboardOK || e.ClipboardID != 1 || e.Text != "" {
		t.Fatal("write receipt", e)
	}
	report["WriteReceipt"] = 1
	h.RequestClipboard(scene.ClipboardRequest{ID: 2})
	if _, ok = h.TakeClipboardRequest(); !ok || !h.CompleteClipboard(2, true, "Português😀") {
		t.Fatal("paste")
	}
	e = h.PollControl(0)
	if e.Kind != scene.ClipboardResultKind || !e.ClipboardOK || e.ClipboardID != 2 || e.Text != "Português😀" {
		t.Fatal("paste receipt", e)
	}
	report["UnicodePaste"] = 1
	h.RequestClipboard(scene.ClipboardRequest{ID: 3, Write: true, Text: "cut"})
	if _, ok = h.TakeClipboardRequest(); !ok {
		t.Fatal("take cut")
	}
	h.NativeFocusLost()
	if h.CompleteClipboard(3, true, "") || h.PollControl(0).Kind != 8 {
		t.Fatal("stale cut")
	}
	e = h.PollControl(0)
	if e.Kind != scene.ClipboardResultKind || e.ClipboardID != 3 || e.ClipboardOK {
		t.Fatal("failed cut receipt", e)
	}
	report["StaleCut"] = 1
	h.SetIMEFocus(scene.IMEFocus{})
	f.Generation++
	h.SetIMEFocus(f)
	h.RequestClipboard(scene.ClipboardRequest{ID: 4})
	if _, ok = h.TakeClipboardRequest(); !ok {
		t.Fatal("take paste")
	}
	if !h.CompleteClipboard(4, true, string([]byte{0xff})) {
		t.Fatal("invalid text result")
	}
	e = h.PollControl(0)
	if e.ClipboardOK || e.Text != "" {
		t.Fatal("invalid UTF8 accepted", e)
	}
	report["InvalidUTF8"] = 1
	if dir := os.Getenv("VOA_ANDROID_CLIPBOARD_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-clipboard.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%d Android clipboard checks", len(report))

}
