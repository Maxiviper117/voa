package unified

import (
	"github.com/Maxiviper117/voa/internal/runtime"
)

// Mailbox transfers the latest scene from the app to the render thread.
type Mailbox = runtime.Mailbox

// Event identifies an action targeted against a presented scene.
type Event = runtime.Event

// Queue buffers targeted input for the app thread.
type Queue = runtime.Queue

// NewQueue creates a bounded queue for input events.
func NewQueue(capacity int) *Queue { return runtime.NewQueue(capacity) }
