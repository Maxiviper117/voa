package androidhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidIMEContract(t *testing.T) {
	h := New(60)
	defer h.Stop()
	report := map[string]int{}
	need := func(name string, v bool) {
		t.Helper()
		if !v {
			t.Fatalf("%s: state %+v", name, h.IMESnapshot())
		}
		report[name] = 1
	}
	f := scene.IMEFocus{Session: 7, Generation: 9, Revision: 1, Surrounding: scene.BuildIMESurrounding("A😀BC", 4, 4)}
	h.Attach(info(1), newDrawable())
	h.SetIMEFocus(f)
	need("BeforePresent", !h.IMESnapshot().Active)
	submit(t, h, 1)
	h.SetIMEFocus(f)
	s := h.IMESnapshot()
	token := s.Token
	need("Opened", s.Active && s.Full && s.View.Text == "A😀BC" && s.View.Cursor == 5)
	need("Nested", h.EditIME(token, IMEBegin, "", 0, 0) && h.EditIME(token, IMEBegin, "", 0, 0))
	need("Marked", h.EditIME(token, IMERegion, "", 1, 3) && h.EditIME(token, IMECompose, "日本", 1, 0) && h.EditIME(token, IMESelection, "", 4, 5))
	s = h.IMESnapshot()
	need("Shadow", s.View.Text == "A日本BC" && s.View.MarkStart == 1 && s.View.MarkEnd == 3 && s.View.Anchor == 4 && s.View.Cursor == 5)
	need("InnerEnd", h.EditIME(token, IMEEnd, "", 0, 0) && h.PollControl(0).Kind == 0)
	need("OuterEnd", h.EditIME(token, IMEEnd, "", 0, 0))
	// Calling the app barrier before dequeue cannot reject this event.
	h.ResumeIMEInput()
	e := h.PollControl(0)
	need("BatchDispatched", e.Kind == scene.IMEUpdateKind && e.IMEGeneration == 9 && e.IMESerial == 1 && !e.IMEUpdate.HasCommit())
	need("Queued", h.EditIME(token, IMECommit, "é", 1, 0) && h.IMESnapshot().View.Text == "AéBC" && h.PollControl(0).Kind == 0)
	// Present exactly the first candidate (committed document unchanged).
	f1 := f
	f1.Revision = 2
	f1.AcceptedSerial = e.IMESerial
	f1.Surrounding = scene.BuildIMESurrounding("A😀BC", 4, 3)
	f1.Preedit = &scene.IMEPreedit{Text: "日本", Anchored: true, AnchorStart: 1, AnchorEnd: 2, VisualSelection: scene.IMEByteSelection{Present: true, Cursor: len("A日本BC"), Anchor: len("A日本B")}}
	h.SetIMEFocus(f1)
	need("ReceiptPreservesShadow", h.IMESnapshot().Token == token && h.IMESnapshot().View.Text == "AéBC")
	h.ResumeIMEInput()
	e = h.PollControl(0)
	need("SecondDispatched", e.Kind == scene.IMEUpdateKind && e.IMESerial == 2 && e.IMEUpdate.HasCommit())
	// Failed actor receipt: no replay or stale connection.
	h.ResumeIMEInput()
	s = h.IMESnapshot()
	need("RejectedRetires", s.Token != token && s.View.Text == "A日本BC" && !h.EditIME(token, IMECommit, "x", 1, 0) && h.PollControl(0).Kind == 0)
	token = s.Token
	need("OrderedTouch", h.Touch(1, 3, 7, 20, 20) && h.EditIME(token, IMEFinish, "", 0, 0) && h.Touch(1, 3, 2, 20, 20) && h.PollControl(0).Kind == 7 && h.PollControl(0).Kind == scene.IMEUpdateKind && h.PollControl(0).Kind == 2)
	h.NativeFocusLost()
	h.SetIMEFocus(f1)
	need("StaleFocusBlocked", !h.IMESnapshot().Active)
	need("FocusLost", !h.IMESnapshot().Active && h.PollControl(0).Kind == 8 && !h.EditIME(token, IMECommit, "x", 1, 0))
	h.Attach(info(2), newDrawable())
	submit(t, h, 2)
	h.SetIMEFocus(scene.IMEFocus{})
	f.Generation = 10
	h.SetIMEFocus(f)
	s = h.IMESnapshot()
	need("Replacement", s.Token != token && s.Active && s.View.Text == "A😀BC")
	token = s.Token
	need("SurrogateReject", !h.EditIME(token, IMESelection, "", 2, 2) && h.IMESnapshot().View.Text == "A😀BC")
	need("CodepointDelete", h.EditIME(token, IMESelection, "", 3, 3) && h.EditIME(token, IMEDeleteCodePoints, "", 1, 0) && h.IMESnapshot().View.Text == "ABC")
	h.Detach(2)
	need("DetachedReject", !h.IMESnapshot().Active && !h.EditIME(token, IMECommit, "x", 1, 0))
	h.Attach(info(3), newDrawable())
	submit(t, h, 3)
	f.Generation = 11
	f.Surrounding = nil
	h.SetIMEFocus(f)
	private := h.IMESnapshot()
	need("PrivateUndisclosed", private.Active && !private.Full && private.View.Text == "" && !h.EditIME(private.Token, IMESelection, "", 0, 1))
	f.Generation = 12
	f.Surrounding = scene.BuildIMESurrounding("A😀BC", 4, 4)
	h.SetIMEFocus(f)
	s = h.IMESnapshot()
	ticket, _ := h.Redraw(3)
	need("ExposureQueues", h.EditIME(s.Token, IMECommit, "!", 1, 0) && h.PollControl(0).Kind == 0)
	submit(t, h, 3)
	need("ExposureDelivers", h.WaitRedraw(t.Context(), 3, ticket) && h.PollControl(0).Kind == scene.IMEUpdateKind)
	// Soft keyboard insets may trigger surfaceChanged without surface destruction.
	// Never retire the connection just because its own keyboard changes dimensions.
	token = s.Token
	need("SameSurfaceResize", h.Resize(info(4), newDrawable()) && h.IMESnapshot().Token == token && h.IMESnapshot().Full && h.IMESnapshot().View.Text == "A😀BC!")
	need("ResizeWhileEditing", h.EditIME(token, IMECommit, "x", 1, 0) && h.PollControl(0).Kind == 0)
	submit(t, h, 4)
	f.Revision = 2
	f.AcceptedSerial = 1
	f.Surrounding = scene.BuildIMESurrounding("A😀BC!", 5, 5)
	h.SetIMEFocus(f)
	h.ResumeIMEInput()
	need("ResizeReceipt", h.IMESnapshot().Token == token && h.IMESnapshot().View.Text == "A😀BC!x" && h.PollControl(0).Kind == scene.IMEUpdateKind)
	if dir := os.Getenv("VOA_ANDROID_IME_REPORT"); dir != "" {
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-ime.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("%d Android IME checks", len(report))
}
