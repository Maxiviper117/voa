package androidhost

import (
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/app"
	"github.com/Maxiviper117/voa/internal/nativehost"
	"github.com/Maxiviper117/voa/internal/ownraster"
	"github.com/Maxiviper117/voa/internal/platform/androiddemo"
	"github.com/Maxiviper117/voa/internal/platform/androidfont"
	"github.com/Maxiviper117/voa/internal/platform/androidsurface"
	"github.com/Maxiviper117/voa/internal/scene"
)

// Controlled font masks intentionally do not stand in for Android device
// execution. The same actual native APK program/host/CPU painter is exercised.
type fontFixture struct{}

func (fontFixture) Shape(r androidfont.Request) (androidfont.Run, error) {
	var out androidfont.Run
	out.Ascent = float64(r.Size) * .75
	out.Descent = float64(r.Size) * .25
	for off := 0; off < len(r.Text); {
		rr, n := utf8.DecodeRuneInString(r.Text[off:])
		out.Carets = append(out.Carets, androidfont.Caret{Byte: off, Primary: out.Width, Secondary: out.Width})
		out.Glyphs = append(out.Glyphs, androidfont.Glyph{Face: 1, Glyph: uint32(rr), X: out.Width})
		out.Width += float64(r.Size) * .55
		off += n
	}
	out.Carets = append(out.Carets, androidfont.Caret{Byte: len(r.Text), Primary: out.Width, Secondary: out.Width})
	return out, nil
}
func (fontFixture) Raster(k androidfont.MaskKey) (androidfont.Mask, error) {
	return androidfont.Mask{Pixels: ownraster.NewMask(4, 5, []byte{0, 255, 255, 0, 255, 0, 0, 255, 255, 255, 255, 255, 255, 0, 0, 255, 255, 0, 0, 255}), Top: -5}, nil
}

type imageDrawable struct {
	*drawable
	mu     sync.Mutex
	pixels []uint32
}

func (d *imageDrawable) Submit(s *ownraster.Surface, rects []image.Rectangle) (int, error) {
	n, e := d.drawable.Submit(s, rects)
	if e != nil {
		return n, e
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.pixels) != len(s.Pixels) {
		d.pixels = make([]uint32, len(s.Pixels))
	}
	for _, r := range rects {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			lo, hi := y*s.W+r.Min.X, y*s.W+r.Max.X
			copy(d.pixels[lo:hi], s.Pixels[lo:hi])
		}
	}
	return n, nil
}
func (d *imageDrawable) capture() []uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.pixels)
}

type targets struct {
	toggle, slider, reset, editor, private, icon scene.Rect
	iconColor                                    uint32
}
type observedPainter struct {
	*nativehost.CPUPainter
	bounds chan targets
}

func parentOf(root, target *scene.Node) *scene.Node {
	for _, c := range root.Children {
		if c == target {
			return root
		}
		if p := parentOf(c, target); p != nil {
			return p
		}
	}
	return nil
}
func inputNode(root *scene.Node, full bool) *scene.Node {
	if root.Kind == "input" && root.AllowIMESurrounding == full {
		return root
	}
	for _, c := range root.Children {
		if n := inputNode(c, full); n != nil {
			return n
		}
	}
	return nil
}
func (p *observedPainter) PrepareMotionScene(root *scene.Node) (nativehost.AtlasStats, error) {
	st, e := p.CPUPainter.PrepareMotionScene(root)
	if e != nil || st.Deferred {
		return st, e
	}
	toggle, label, reset := root.Find("Native switch"), root.Find("40%"), root.Find("Reset settings")
	editor, private := inputNode(root, true), inputNode(root, false)
	icon := root.Find("lucide/zap")
	if toggle != nil && label != nil && reset != nil && editor != nil && private != nil && icon != nil {
		slider := parentOf(root, label)
		if slider != nil && len(slider.Children) > 0 {
			select {
			case p.bounds <- targets{toggle.Bounds, slider.Children[0].Bounds, reset.Bounds, editor.Bounds, private.Bounds, icon.Bounds, uint32(icon.Style.FG)}:
			default:
			}
		}
	}
	return st, nil
}

func TestAndroidAppProgramTouch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	h := New(120)
	d := &imageDrawable{drawable: newDrawable()}
	if !h.Attach(androidsurface.Info{Epoch: 1, Width: 360, Height: 640, Density: 1}, d) {
		t.Fatal("attach")
	}
	p := androiddemo.Program(func(e error) { t.Log(e) })
	p.History = &app.History[androiddemo.Model, androiddemo.Message]{}
	painter, e := nativehost.NewCPUPainter(h, androidfont.SceneFonts{Cache: androidfont.NewCache(fontFixture{})})
	if e != nil {
		t.Fatal(e)
	}
	observed := &observedPainter{CPUPainter: painter, bounds: make(chan targets, 1)}
	initial, ok := h.Redraw(1)
	if !ok {
		t.Fatal("redraw")
	}
	done := make(chan error, 1)
	go func() { done <- app.RunHosted(ctx, p, h, observed) }()
	defer func() {
		h.Stop()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(time.Second):
			t.Error("actor failed to stop")
		}
	}()
	if !h.WaitRedraw(ctx, 1, initial) {
		t.Fatal("initial native receipt")
	}
	var bounds targets
	select {
	case bounds = <-observed.bounds:
	case <-ctx.Done():
		t.Fatal("no control layout")
	}
	first := d.capture()
	// Measure the actual composited icon in the app's admitted framebuffer,
	// not an isolated mask or an unpresented scene.
	iconPixels := 0
	stableIcon := func(pixels []uint32) bool {
		for y := int(bounds.icon.Y); y < int(bounds.icon.Y+bounds.icon.H); y++ {
			for x := int(bounds.icon.X); x < int(bounds.icon.X+bounds.icon.W); x++ {
				idx := y*360 + x
				if pixels[idx] != first[idx] {
					return false
				}
			}
		}
		return true
	}
	for y := int(bounds.icon.Y); y < int(bounds.icon.Y+bounds.icon.H); y++ {
		for x := int(bounds.icon.X); x < int(bounds.icon.X+bounds.icon.W); x++ {
			pixel := first[y*360+x]
			r, g, b := int(pixel>>16&255), int(pixel>>8&255), int(pixel&255)
			fr, fg, fb := int(bounds.iconColor>>16&255), int(bounds.iconColor>>8&255), int(bounds.iconColor&255)
			if r >= fr && r-fr <= 24 && g >= fg && g-fg <= 24 && b >= fb && b-fb <= 24 {
				iconPixels++
			}
		}
	}
	if iconPixels < 10 {
		t.Fatal("native app icon missing", bounds.icon, iconPixels)
	}

	tap := func(id uint64, b scene.Rect) {
		t.Helper()
		x, y := b.X+b.W/2, b.Y+b.H/2
		if !h.Touch(1, id, 7, x, y) || !h.Touch(1, id, 2, x, y) {
			t.Fatal("touch rejected", b)
		}
	}
	modelWhen := func(predicate func(androiddemo.Model) bool) androiddemo.Model {
		t.Helper()
		for {
			entries := p.History.Entries()
			if len(entries) > 0 {
				story, e := p.History.Replay(p, entries[len(entries)-1].Sequence)
				if e != nil {
					t.Fatal(e)
				}
				m := story.Model()
				story.Close()
				if predicate(m) {
					ticket, ok := h.Redraw(1)
					if !ok || !h.WaitRedraw(ctx, 1, ticket) {
						t.Fatal("typed update did not reach native surface")
					}
					return m
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("native control transition missed")
			case <-time.After(2 * time.Millisecond):
			}
		}
	}
	tap(1, bounds.toggle)
	modelWhen(func(m androiddemo.Model) bool { return !m.Enabled })
	if slices.Equal(first, d.capture()) {
		t.Fatal("switch changed model but not native pixels")
	}
	track := bounds.slider
	if !h.Touch(1, 2, 7, track.X+track.W*.4, track.Y+track.H/2) ||
		!h.Touch(1, 2, 6, track.X+track.W*.85, track.Y+track.H/2) ||
		!h.Touch(1, 2, 2, track.X+track.W*.85, track.Y+track.H/2) {
		t.Fatal("slider drag rejected")
	}
	changed := modelWhen(func(m androiddemo.Model) bool { return m.Volume > 70 })
	tap(3, bounds.reset)
	reset := modelWhen(func(m androiddemo.Model) bool { return m.Enabled && m.Volume == 40 && m.Count == 1 })
	tap(4, bounds.editor)
	for !h.IMESnapshot().Full {
		select {
		case <-ctx.Done():
			t.Fatal("editor not presented")
		case <-time.After(time.Millisecond):
		}
	}
	ime := h.IMESnapshot()
	beforeEdit := d.capture()
	// Real controlled editor receives a native UTF-16 batch; composition is
	// followed by a queued commit while its first receipt is in flight.
	if !h.EditIME(ime.Token, IMEBegin, "", 0, 0) || !h.EditIME(ime.Token, IMESelection, "", 0, 3) ||
		!h.EditIME(ime.Token, IMECompose, "A😀BC", 1, 0) || !h.EditIME(ime.Token, IMEEnd, "", 0, 0) ||
		!h.EditIME(ime.Token, IMECommit, "é", 1, 0) {
		t.Fatal("editor native edit rejected", h.IMESnapshot())
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Name == "é" })
	if h.IMESnapshot().View.Text != "é" || slices.Equal(beforeEdit, d.capture()) {
		t.Fatal("native editor receipt or pixels missing", h.IMESnapshot())
	}
	// Actual typed clipboard actor must only cut after a confirmed native
	// write; a failed write cannot mutate the model.
	h.ObserveClipboard(func() {})
	waitReq := func() scene.ClipboardRequest {
		t.Helper()
		for {
			if req, ok := h.TakeClipboardRequest(); ok {
				return req
			}
			select {
			case <-ctx.Done():
				t.Fatal("no actor clipboard request")
			case <-time.After(time.Millisecond):
			}
		}
	}
	token := h.IMESnapshot().Token
	if !h.ClipboardAction(token, 'a') {
		t.Fatal("select all")
	}
	for h.IMESnapshot().View.Cursor == h.IMESnapshot().View.Anchor {
		select {
		case <-ctx.Done():
			t.Fatal("select all not presented")
		case <-time.After(time.Millisecond):
		}
	}
	token = h.IMESnapshot().Token
	if !h.ClipboardAction(token, 'x') {
		t.Fatal("cut")
	}
	cut := waitReq()
	if !cut.Write || cut.Text != "é" || !h.CompleteClipboard(cut.ID, false, "") {
		t.Fatal("failed write")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Name == "é" })
	// Wait until the failed result is consumed before issuing another intent.
	for !h.ClipboardAction(h.IMESnapshot().Token, 'x') {
		select {
		case <-ctx.Done():
			t.Fatal("cut retry not admitted")
		case <-time.After(time.Millisecond):
		}
	}
	cut = waitReq()
	if !cut.Write || cut.Text != "é" || !h.CompleteClipboard(cut.ID, true, "") {
		t.Fatal("confirmed write")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Name == "" })
	// An actor model commit precedes its published native IME receipt.
	// The cut changes the document and may retire the old connection;
	// offer paste only on the new empty editor snapshot, not an old token.
	for {
		view := h.IMESnapshot()
		if view.Active && view.Full && view.View.Text == "" {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("confirmed cut not presented to IME")
		case <-time.After(time.Millisecond):
		}
	}
	for !h.ClipboardAction(h.IMESnapshot().Token, 'v') {
		select {
		case <-ctx.Done():
			t.Fatal("paste not admitted")
		case <-time.After(time.Millisecond):
		}
	}
	paste := waitReq()
	if paste.Write || !h.CompleteClipboard(paste.ID, true, "Português😀") {
		t.Fatal("native paste")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Name == "Português😀" })
	// Physical keys use existing UI controls, not an independent editor.
	// End, shift-left selects the supplementary scalar, then space and
	// repeated layout-translated characters replace it exactly once each.
	for _, k := range []struct {
		code          int
		char          rune
		shift, repeat bool
	}{
		{123, 0, false, false}, {21, 0, true, false}, {62, ' ', false, false}, {33, 'é', false, false}, {33, 'é', false, true},
	} {
		if !h.HardwareKey(1, 0, k.code, k.char, k.shift, false, k.repeat) {
			t.Fatal("hardware key rejected", k)
		}
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Name == "Português éé" })
	oldToken := h.IMESnapshot().Token
	tap(5, bounds.private)
	for {
		state := h.IMESnapshot()
		if state.Active && !state.Full && state.Token != oldToken {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("private editor not presented")
		case <-time.After(time.Millisecond):
		}
	}
	private := h.IMESnapshot()
	if private.View.Text != "" || h.EditIME(private.Token, IMESelection, "", 0, 1) || h.EditIME(private.Token, IMEDelete, "", -1, 0) {
		t.Fatal("private context exposed or guessed")
	}
	beforePrivate := d.capture()
	if !h.EditIME(private.Token, IMECompose, "日本", 1, 0) || !h.EditIME(private.Token, IMEFinish, "", 0, 0) || !h.EditIME(private.Token, IMECommit, "😀", 1, 0) {
		t.Fatal("limited operations rejected", h.IMESnapshot())
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀" })
	if s := h.IMESnapshot(); s.Full || s.View.Text != "" || s.Token != private.Token || slices.Equal(beforePrivate, d.capture()) {
		t.Fatal("private actor receipt/presentation", s)
	}
	// Real actor receives exactly one text event for a combined character
	// and one atomic two-scalar event for a non-combining pair. The resolver
	// is controlled in Linux; real APK JNI calls Android KeyCharacterMap.
	for _, scalar := range []rune{'e', 'x'} {
		if !h.HardwareKeyNative(1, 0, 1, 75, acuteMarker, false, false, false, fakeDeadChar) ||
			!h.HardwareKeyNative(1, 0, 1, 33, scalar, false, false, false, fakeDeadChar) {
			t.Fatal("dead-key admission")
		}
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀é´x" })
	// Native scalar deletion and UTF-16 deletion resolve only inside the
	// controlled actor; no private document appears in the native query.
	token = h.IMESnapshot().Token
	beforeDelete := d.capture()
	if !h.EditIME(token, IMEDeleteCodePoints, "", 3, 0) {
		t.Fatal("scalar deletion rejected")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀" })
	if !h.EditIME(token, IMEDelete, "", 2, 0) {
		t.Fatal("UTF16 deletion rejected")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本" })
	if s := h.IMESnapshot(); s.Full || s.View.Text != "" || s.Token != token || slices.Equal(beforeDelete, d.capture()) {
		t.Fatal("limited deletion receipt or pixels", s)
	}
	// A split surrogate must reject the whole operation, retire the
	// connection and drop the subsequent queued edit instead of replaying it.
	if !h.EditIME(token, IMECommit, "😀", 1, 0) {
		t.Fatal("commit")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀" })
	if !h.EditIME(token, IMEDelete, "", 1, 0) {
		t.Fatal("admission")
	}
	// The failure may be processed before this callback; either queueing
	// and dropping it or rejecting its retired token is correct.
	h.EditIME(token, IMECommit, "BAD", 1, 0)
	for h.IMESnapshot().Token == token {
		select {
		case <-ctx.Done():
			t.Fatal("invalid relative deletion did not retire")
		case <-time.After(time.Millisecond):
		}
	}
	if h.EditIME(token, IMECommit, "STALE", 1, 0) {
		t.Fatal("old token accepted")
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀" })
	if s := h.IMESnapshot(); s.Full || s.View.Text != "" || !s.Active || !h.EditIME(s.Token, IMECommit, "!", 1, 0) {
		t.Fatal("private document leaked or replacement connection unavailable", s)
	}
	modelWhen(func(m androiddemo.Model) bool { return m.Note == "日本😀!" })

	if !stableIcon(d.capture()) {
		t.Fatal("static icon changed after unrelated app updates")
	}
	t.Log("actual actor physical keyboard navigation, selection and Unicode repeat committed")
	t.Log("actual actor cut requires confirmed write; native Unicode paste committed")
	if dir := os.Getenv("VOA_ANDROID_APP_TOUCH_REPORT"); dir != "" {
		report := map[string]int{"Switch": 1, "Slider": 1, "ResetVolume": reset.Volume, "Count": reset.Count, "Pixels": 1, "IMECommit": 1, "IMEPixels": 1, "FailedCut": 1, "ConfirmedCut": 1, "UnicodePaste": 1, "PhysicalKeys": 1, "LimitedIME": 1, "DeadKey": 1, "LimitedDelete": 1, "IconPixels": 1}
		b, _ := json.Marshal(report)
		if e := os.WriteFile(filepath.Join(dir, "android-app-touch.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("real Android demo editor composed supplementary Unicode and committed é")
	t.Logf("real Android demo Program: slider %d -> reset %d, %d surface posts", changed.Volume, reset.Volume, d.posts.Load())
}
