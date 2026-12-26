//go:build !android && (linux || (windows && amd64))

package render

import (
	"fmt"
	"time"

	"github.com/Maxiviper117/voa/internal/platform"
)

// AwaitFixtureFrame retries nonblocking presentation for scripted captures.
// Interactive render loops must instead continue pumping their native events.
func AwaitFixtureFrame(w *platform.Window, draw func() (platform.AtlasStats, error)) (platform.AtlasStats, error) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st, e := draw()
		if e != nil || !st.Deferred {
			return st, e
		}
		if e := platform.PumpPresentationFixture(w); e != nil {
			return st, e
		}
		time.Sleep(time.Millisecond)
	}
	return platform.AtlasStats{}, fmt.Errorf("scripted native presentation timed out")
}
