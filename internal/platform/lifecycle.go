//go:build !android && (linux || (windows && amd64))

package platform

// PumpLifecycle processes OS events without consuming ordered user input.
// Window watches flag exposure and resize. SDL3 also reports device changes.
func PumpLifecycle(w *Window) (bool, error) {
	defer w.armLivePump()()
	if w.host != nil {
		err := w.host.pump()
		if err != nil {
			w.hostErr = err
		}
		return w.host.closing(), err
	}
	return w.pumpLegacyLifecycle()
}

// QueueWindowClose posts a close request for one native window.
func QueueWindowClose(w *Window) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 1})
	}
	return w.queueLegacyClose()
}

// QueueQuit enqueues native quit for owner-thread lifecycle fixtures.
func QueueQuit() bool { return queueLegacyQuit() }

// QueueExpose requests a redraw through the native window watch. Native
// hosts require the owner thread; workers must use a registered FrameWake.
func QueueExpose(w *Window) bool { return w.injectChange(false) }

// QueueKey enqueues a native key without consuming earlier pending input.
func QueueKey(w *Window, key int) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 5, Key: key})
	}
	return w.queueLegacyKey(key)
}

// QueueFixtureText leaves a fixed text event in SDL for ordered delivery tests.
// Its static storage outlives the SDL3 event even on early shutdown.
func QueueFixtureText(w *Window) bool {
	if w.host != nil {
		return w.host.inject(ControlInput{Kind: 4, Text: "abc"})
	}
	return w.queueLegacyFixtureText()
}

// ResizeFixture requests a real native drawable resize on the owning thread.
func ResizeFixture(w *Window, width, height int) {
	if w.host != nil {
		w.host.resize(width, height)
		return
	}
	w.queueLegacyResize(width, height)
}

// QueueLogicalClickFixture posts a click at a logical UI coordinate using the
// native window's current unit transform. It is left for the normal event pump.
func QueueLogicalClickFixture(w *Window, x, y float64) bool {
	if w.host != nil {
		return w.queueHost(ControlInput{Kind: 2, X: x, Y: y})
	}
	nx, ny := w.Metrics().LogicalToNative(x, y)
	return w.queueLegacyClick(nx, ny)
}

// PumpPresentationFixture advances native completion events between scripted
// retries. Ordered input stays queued and no live render callback is armed.
func PumpPresentationFixture(w *Window) error {
	if w.host != nil {
		return w.host.pump()
	}
	return nil
}
