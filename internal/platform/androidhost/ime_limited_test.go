package androidhost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Maxiviper117/voa/internal/scene"
)

func TestAndroidLimitedIMEContract(t *testing.T) {
	h := New(60)
	defer h.Stop()
	rep := map[string]int{}
	need := func(name string, ok bool) {
		t.Helper()
		if !ok {
			t.Fatal(name, h.IMESnapshot())
		}
		rep[name] = 1
	}
	h.Attach(info(1), newDrawable())
	submit(t, h, 1)
	f := scene.IMEFocus{Session: 1, Generation: 1, Revision: 1}
	h.SetIMEFocus(f)
	token := h.IMESnapshot().Token
	edit := func(op IMEOperation, text string, a, b int) bool { return h.EditIME(token, op, text, a, b) }
	receipt := func(e scene.ControlInput) {
		t.Helper()
		f.Revision++
		f.AcceptedSerial = e.IMESerial
		h.SetIMEFocus(f)
		h.ResumeIMEInput()
	}
	s := h.IMESnapshot()
	need("NoQuery", s.Active && !s.Full && s.View.Text == "" && !s.View.Marked)
	need("NoGuessedRange", !edit(IMESelection, "", 0, 1) && !edit(IMERegion, "", 0, 1) && !edit(IMEDelete, "", -1, 0) && !edit(IMEDeleteCodePoints, "", 0, scene.MaxClipboardBytes+1) && !edit(IMECommit, "x", 0, 0))
	need("NestedAtomic", edit(IMEBegin, "", 0, 0) && edit(IMEBegin, "", 0, 0) && edit(IMECompose, "日", 1, 0) && edit(IMECompose, "日本", 1, 0) && edit(IMEEnd, "", 0, 0) && h.PollControl(0).Kind == 0 && edit(IMEEnd, "", 0, 0))
	e := h.PollControl(0)
	need("PreeditOnly", e.Kind == scene.IMEUpdateKind && e.IMEUpdate.Preedit.Text == "日本" && !e.IMEUpdate.HasCommit() && h.IMESnapshot().View.Text == "")
	need("QueuedFinish", edit(IMEFinish, "", 0, 0) && edit(IMECommit, "😀", 1, 0) && h.PollControl(0).Kind == 0)
	receipt(e)
	e = h.PollControl(0)
	need("FinishOnce", e.IMEUpdate.Commit == "日本" && e.IMESerial == 2 && !e.IMEUpdate.Replace.Present)
	receipt(e)
	e = h.PollControl(0)
	need("FollowupUnicode", e.IMEUpdate.Commit == "😀" && e.IMESerial == 3)
	receipt(e)
	need("ReceiptToken", h.IMESnapshot().Token == token && h.PollControl(0).Kind == 0)
	need("MultipleBatchCommits", edit(IMEBegin, "", 0, 0) && edit(IMECommit, "a", 1, 0) && edit(IMECommit, "b", 1, 0) && edit(IMEEnd, "", 0, 0))
	e = h.PollControl(0)
	need("CombinedCommit", e.IMEUpdate.Commit == "ab")
	receipt(e)
	// Relative lengths are not document offsets; the actor resolves them.
	need("NestedDelete", edit(IMEBegin, "", 0, 0) && edit(IMEBegin, "", 0, 0) && edit(IMEDelete, "", 2, 1) && !edit(IMECommit, "x", 1, 0) && !edit(IMEDeleteCodePoints, "", 1, 0) && edit(IMEEnd, "", 0, 0) && h.PollControl(0).Kind == 0 && edit(IMEEnd, "", 0, 0))
	e = h.PollControl(0)
	need("TypedDelete", e.IMEUpdate.RelativeDelete == (scene.IMERelativeDelete{Unit: scene.IMEDeleteUTF16, Before: 2, After: 1}) && e.IMEUpdate.ContextRevision == f.Revision && e.IMEUpdate.DeleteBefore == 0 && !e.IMEUpdate.HasCommit())
	need("DeleteQueued", edit(IMEDeleteCodePoints, "", 1, 0) && h.PollControl(0).Kind == 0)
	receipt(e)
	e = h.PollControl(0)
	need("ScalarDelete", e.IMEUpdate.RelativeDelete == (scene.IMERelativeDelete{Unit: scene.IMEDeleteScalars, Before: 1}) && e.IMEUpdate.ContextRevision == f.Revision)
	receipt(e)
	need("DeleteNoDisclosure", h.IMESnapshot().Token == token && !h.IMESnapshot().Full && h.IMESnapshot().View.Text == "")
	need("DeleteAfterCommitRejected", edit(IMEBegin, "", 0, 0) && edit(IMECommit, "x", 1, 0) && !edit(IMEDelete, "", 1, 0) && edit(IMEEnd, "", 0, 0))
	e = h.PollControl(0)
	need("OnlyPriorCommit", e.IMEUpdate.Commit == "x" && e.IMEUpdate.RelativeDelete.Unit == scene.IMEDeleteNone)
	receipt(e)
	need("RejectedDrops", edit(IMECommit, "X", 1, 0) && edit(IMECommit, "Y", 1, 0) && h.PollControl(0).Kind == scene.IMEUpdateKind)
	h.ResumeIMEInput()
	need("NoReplay", h.IMESnapshot().Token != token && !edit(IMECommit, "stale", 1, 0) && h.PollControl(0).Kind == 0)
	// A cropped document must not appear in the Android connection or permit
	// any range transaction. Only a blind receipt with the same mode survives.
	f.Generation++
	f.Revision = 1
	f.AcceptedSerial = 0
	f.Surrounding = scene.BuildIMESurrounding(strings.Repeat("a", 5000), 2500, 2500)
	if f.Surrounding == nil || !f.Surrounding.Cropped {
		t.Fatal("expected cropped fixture")
	}
	h.SetIMEFocus(f)
	token = h.IMESnapshot().Token
	need("CroppedUndisclosed", h.IMESnapshot().Active && !h.IMESnapshot().Full && h.IMESnapshot().View.Text == "" && !edit(IMESelection, "", 0, 1) && edit(IMECommit, "z", 1, 0))
	e = h.PollControl(0)
	need("CroppedBlind", e.Kind == scene.IMEUpdateKind && e.IMEUpdate.Commit == "z" && !e.IMEUpdate.Replace.Present)
	receipt(e)
	need("CroppedReceipt", h.IMESnapshot().Token == token && !h.IMESnapshot().Full)
	// Changing from cropped to full requires restart, no old pending replay.
	need("ModeChangeQueued", edit(IMECommit, "c", 1, 0) && edit(IMECommit, "d", 1, 0))
	e = h.PollControl(0)
	f.Surrounding = scene.BuildIMESurrounding("short", 5, 5)
	receipt(e)
	need("ModeChangeRetires", h.IMESnapshot().Token != token && h.IMESnapshot().Full && !edit(IMECommit, "x", 1, 0) && h.PollControl(0).Kind == 0)
	// Queue bounded even if native callbacks outrun the actor.
	f.Generation++
	f.Revision = 1
	f.AcceptedSerial = 0
	f.Surrounding = nil
	h.SetIMEFocus(f)
	token = h.IMESnapshot().Token
	for i := 0; i <= limitedCapacity; i++ {
		if !edit(IMECommit, "x", 1, 0) {
			t.Fatal("early overflow", i)
		}
	}
	need("BoundedPending", !edit(IMECommit, "overflow", 1, 0))
	h.NativeFocusLost()
	need("FocusRetires", !h.IMESnapshot().Active && !edit(IMECommit, "x", 1, 0) && h.PollControl(0).Kind == 8 && h.PollControl(0).Kind == 0)
	if dir := os.Getenv("VOA_ANDROID_LIMITED_REPORT"); dir != "" {
		b, _ := json.Marshal(rep)
		if err := os.WriteFile(filepath.Join(dir, "limited-ime.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
