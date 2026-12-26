# Native host boundary

The production app.Program, actor, mailbox, control dispatch, motion and
presented-frame receipt loop are independent of desktop window and font APIs.
A new native launcher constructs a Window and Painter on the native render
owner and calls app.RunHosted. Desktop app.Run opens its existing native
window/atlas and invokes the exact same loop; desktop playback and low-level
fixture access remain desktop-only, not part of the platform-neutral actor.

Window owns ordered native input, lifecycle processing, thread-safe wake,
committed drawable metrics and native IME/drop/clipboard configuration.
Except the wake notification, the loop calls its methods on the render owner.
Painter prepares the mounted scene, draws it and supplies the candidate caret
rect. Deferred means *nothing new may be published*: the renderer retains its
last presented hit geometry, the actor's receipt barrier stays in force and
the host must continue lifecycle processing until retry succeeds.

CPUPainter uses rendergeo.CPUScene and the shared native CPU retained engine.
A CPUDrawable's SyncCPU returns a coherent monotonic surface epoch, DPI and
latched exposure request; SubmitCPU accepts only the admitted epoch and returns
actual transferred pixels. A stale/deferred transfer forces full damage on the
next attempt even if the retained scene has already rasterized those pixels.
No current surface is a normal paused state, not an excuse to publish fixture
geometry. The newest root is prepared when a new surface attaches. A same-size
replacement or exposure also invalidates the last transfer. Native GPU
presentation can implement the same Painter contract directly.

Host-only tests exercise the actual app.Program with controlled buttons,
actual retained CPU pixels, two deferred native posts, exact frame admission
before ordered input and clean shutdown. Other tests exercise stale epochs,
expose, resize and scale-aware candidate rect. They do not claim a physical
Android or Cocoa device. Android and Darwin app/ui/render packages compile
without desktop cgo; the next native Activity/NSApplication launcher supplies
the real native event and surface adapter.
