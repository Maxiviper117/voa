# Native Wayland window, seat and rendering host

Wayland is a native Linux display protocol, not a renderer. Voa owns its
application, window connection, XDG shell surface, retained CPU raster and
shared-memory buffer pool. No SDL, XWayland, WebView, Cairo scene painter or
external GUI toolkit participates in this backend.

```mermaid
flowchart LR
    App[app.Program] --> Render[Owner-thread retained raster]
    Render --> Buffer[Three wl_shm slots]
    Buffer --> Compositor[Wayland compositor]
    Compositor -->|release / configure / scale| Host[Wayland host]
    Host --> Render
    Worker -->|wake pipe| Host
```

Build on Linux with the ordinary font and XCB prerequisites plus
`libwayland-dev` (Wayland client headers 1.22+).

```sh
make run-studio # automatic Wayland/X11 + GPU/CPU policy
make run-studio BACKEND=wayland # strict Wayland CPU
# Or select the host directly:
VOA_WINDOW_HOST=wayland go run -tags nativewayland ./cmd/studio
```

The default Linux make build includes both native hosts and Vulkan support.
With `nativewayland` compiled, native/auto chooses Wayland when WAYLAND_DISPLAY,
WAYLAND_SOCKET or a Wayland XDG_SESSION_TYPE indicates that session. It can
fall back to X11 when DISPLAY is available, not to SDL in a native build.
Explicit VOA_WINDOW_HOST=wayland or x11 requires that host. The CPU-only
tag uses Voa CPU; with both nativewayland,nativevulkan, Auto tries qualified
Vulkan and preserves the same native owner on CPU fallback, including
one-shot inherited WAYLAND_SOCKET connections. Explicit GPU never silently
falls back to CPU. The ordinary untagged Win32/XCB build stays available.
Actual compositor/GPU/input acceptance is still required; the automatic
host selector is tested separately from real desktop interoperability.

```sh
make run-studio BACKEND=wayland-gpu
```

## Ownership and lifecycle

- Bounded registry/initial configure handshake, empty initial commit, XDG
  configure serial acknowledged before committing pixels. Client-size
  requests adjust content extent; the compositor controls interactive resize.
- Owner-thread event dispatch with `wl_display_prepare_read`, matching
  read or cancel, nonblocking flush, and pollable cross-thread wake pipe.
  Wayland has no Win32-style modal sizing loop; configurations are applied
  during regular dispatch.
- Logical surface extent and physical backing pixels are distinct. Output
  scale/refresh and preferred buffer scale are tracked, with fractional scale
  and viewporter support when both globals are advertised.
- Three bounded memfd-backed XRGB8888 slots. Reuse only after
  `wl_buffer.release`. A busy pool defers, not fails or overwrites memory.
  Track each slot's missed damage bounding rectangle; copy its catchup plus
  the current damage, or all pixels for a new extent. Measure actual copied
  pixels separately from compositor-visible damage. Readback is the latest
  committed client buffer, not output scanout.
- XDG close and suspended state propagate to the Voa owner. Request
  server-side decoration where supported; fall back to Voa-owned client chrome.

## Native window frame

Voa requests XDG server-side decorations when available. If the decoration
manager is missing or the compositor selects client-side mode, Voa draws a
titlebar and thin resize edges in four synchronized wl_subsurface children.
They are separate from the application's scene, input coordinate space and
renderer. Title glyphs use the existing native Pango/Cairo font stack; the
frame, antialiased icons and borders are Voa's own pixels. The caption controls
honor compositor window-management capabilities.

XDG window geometry includes decoration margins; configured window sizes
are converted back to content sizes. Maximized windows retain the titlebar
without resize borders; fullscreen and server-decorated windows hide the
client chrome. Fractional-scale child buffers use viewporter destinations
in surface-local units. Mouse and touch route decoration gestures outside
application controls: move, edge/corner resize, window menu, minimize,
maximize/restore, and double-click maximize. Window-system move/resize/menu
requests use the exact native seat gesture serial. Close and other buttons
require release over the pressed target; cancelled touch or changed geometry
cannot activate a button.

Each child owns three bounded wl_shm slots. Unchanged children retain their
buffers: height-only resize regenerates the side strips, width-only resize
regenerates caption and bottom, and activation repaints only the caption.
The frame reserves the complete latest geometry before any child is staged. If a slot is unavailable, the
parent frame defers without transferring content or committing a partial
frame. CPU stages children immediately before its parent commit; Vulkan
reserves before acquire and invokes a borrowed owner-thread hook only after
a real image has been acquired and submitted, immediately before QueuePresent.
A deferred acquire never transfers child ownership. Failed present after
staging destroys those child roles and their mappings instead of rewriting
compositor-owned memory; the next attempt builds fresh children. The
hook is not a Go callback, renderer dependency, or extra per-frame copy.

The fixture renders actual frame pixels and checks geometry/lifetime/controller
actions. Genuine headless Vulkan verifies the late hook and failed-stage
recovery, but a real compositor is still required to validate child surfaces,
interactive move/resize, decorations, output transitions and accessibility.
For compositor verification, VOA_WAYLAND_DECORATION=client requests client
chrome explicitly; the compositor still decides the negotiated mode.
TestWaylandDesktopCSD measures actual synchronized child buffer releases
when that mode is selected.

## Native seat input

- Bind the first Wayland seat and respond to changing pointer, touch and
  keyboard capabilities. One ordered native FIFO with bounded growth; only
  adjacent motion of the same contact may be sampled together.
- Mouse implicit grabs and touchscreen contacts use the shared primary-contact
  dispatch contract. Focus/capability loss cancels active contacts; late
  release cannot activate a control. Vertical high-resolution wheel events
  prefer value120 over discrete and continuous values, avoiding double counts.
- Import the compositor's XKB keymap through its bounded fd, apply depressed,
  latched and locked modifiers and layout group, use Compose/dead keys and
  UTF-8 commits. Unconsumed Ctrl/Alt/Super shortcuts do not emit text. Repeat
  uses compositor rate/delay and one monotonic deadline; release and focus loss
  cancel it, and a late wake skips missed periods rather than bursting.
- Cursor theme shapes use the pointer-enter serial, current scale and a native
  cursor surface. A static fallback image is used; animation remains separate.

Multiple independent seats, pen tablets, drag initiation and accessibility
require separate protocol integrations and tests.
Physical input and cursor display remain unverified
in the restricted cloud; this is not yet full production platform parity.

## Native Wayland text input

When the compositor advertises text-input-v3, Voa binds the text-input object
for its native seat. Surface enter enables the presented editor; changing
editor generations disables the old context before enabling the next one.
Surface leave clears preedit without sending requests to the departed surface.

Preedit, commit and surrounding deletion callbacks accumulate until `done`;
then one atomic immutable editor input travels through the ordinary seat
FIFO. A bounded history associates compositor commit serials with their
editor generations and offered surrounding-window limits. Different batches
can legitimately share a protocol serial. An older serial for the same
editor may still deliver a batch, but pending state updates wait until
matching `done`; older editor generations and evicted serials are rejected.
Actor receipts and presented geometry gate subsequent surrounding/rectangle
updates, including two batches received during one protocol dispatch.

Surrounding text is private by default (sensitive-data hint); only explicit
editor opt-in sends the bounded committed snapshot. Malformed UTF-8,
partial-byte indexes, unauthorized deletion and oversized composing payloads
are rejected atomically by the editor contract. The cursor rectangle is in
surface-local units. Ordinary compositor-unconsumed keyboard events still
travel through XKB, including when text-input-v3 is unavailable.

See [native input-method composition](ime-composition.md) for the shared
CPU/GPU editor projection. The native fixture exercises actual callback
handling, serialization, ordered FIFO and lifetime rules, not a real
compositor or IBus/Fcitx interaction. Physical candidate placement, IME
input, private/sensitive hints and compositor differences remain acceptance
requirements.

## Wayland clipboard

The native owner binds the compositor's data-device manager for its seat.
Clipboard reads are initiated only by an explicit application request while
focused. The selected UTF-8/plain-text offer is read through a nonblocking pipe
with a 1 MiB bound, bounded per-pump budget and timeout; partial reads do not
publish a success. Invalid UTF-8 or embedded NUL returns a failure receipt
rather than truncating the text.

Writes require a fresh user-gesture serial, consumed once. Wayland's
`set_selection` request is not an ownership acknowledgement. Offer a random
opaque MIME marker with the normal text types and acknowledge the application's
write only after the compositor returns that exact marker in the focused
client's selection event. A stale marker, superseded request, focus loss or
timeout cannot cause the editor to delete a cut selection. Each destination
write uses an immutable bounded source snapshot; broken readers cannot kill the
application via SIGPIPE. Pipe completion participates in the normal native
poll loop without blocking rendering. Receive-only native drag/drop uses the same data-device context.

The fixture uses real pipes but injects compositor ownership notifications.
It is not a cross-application clipboard exchange test; actual compositor
ownership/clipboard-manager behavior still requires desktop acceptance.

## Wayland external drops

The presented renderer advertises clipped opt-in regions with stable target
IDs, revisions and supported formats. Native drag enter/motion selects only
the topmost region and negotiates COPY. An incompatible topmost region cannot
fall through to a background target. Only after an actual drop with the
compositor's selected COPY action is the accepted text or URI-list requested.
Data arrives in a separate bounded nonblocking pipe; clipboard transfers may
continue independently. A target must remain the same generation throughout
the read, or the offer is retired.

Go decodes only valid UTF-8 text and local file URI lists without opening files.
A read result carries the exact presented zone ID/revision and monotonic
receipt serial. An invalid or stale payload, expired queue entry, or rejected
actor receipt destroys the offer without reporting success. The compositor
receives `wl_data_offer.finish` only after an exact accepted actor receipt.
The destination never negotiates MOVE. A leave event after drop does not
cancel an already admitted transfer, and receipt expiration remains bounded.
Dragging out is a separate capability.

The explicit fixture uses real pipes with injected drag actions. Actual
cross-application Wayland drag/drop still requires desktop acceptance.

## Wayland native Vulkan

The Vulkan owner borrows the same real `wl_display` and XDG `wl_surface` using
`VK_KHR_wayland_surface`. The Wayland owner stages configured logical geometry,
buffer scale and viewport before Vulkan presentation, never attaching its CPU
buffer to the GPU path. A stale or suspended extent defers. Auto can recover
a lost GPU to the existing native host and CPU presenter; explicit GPU
reports the failure. Physical-device qualification remains the existing
hardware-only policy. A constrained software-device admission exists only
for explicit Wayland validation/readback fixtures, never normal app startup.

Unchanged geometry is not restaged for every frame. The native C fixture verifies configure, stale extent, suspension, fractional sizing and staged geometry counts.

The ordinary headless Vulkan tests still verify actual Vulkan work, including
portable same-host CPU recovery on simulated device loss, but are
not Wayland WSI acceptance. A real compositor and a qualifying driver are
required for the separate native Vulkan gate:

```sh
VOA_WAYLAND_GPU_DESKTOP=1 go test -tags nativewayland,nativevulkan -run '^TestWaylandVulkanDesktop$' -v ./internal/platform
```

For that explicit validation only, `VOA_WAYLAND_GPU_VERIFY_SOFTWARE=1` admits
a conformant software Vulkan device if the required WSI extensions are
available. Real GPU/Wayland compositor acceptance remains pending.

## Verification

```sh
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandBufferContract -v
bash model/verify-wayland-buffers.sh
bash model/verify-wayland-seat.sh
bash model/verify-wayland-clipboard.sh
bash model/verify-wayland-drop.sh
bash model/verify-wayland-gpu.sh
bash model/verify-wayland-ime.sh
bash model/verify-wayland-decoration.sh
bash model/verify-native-host-selection.sh
python tools/acceptance/run.py NativeHostPreference
python tools/acceptance/run.py NativeHostPreference --negative-control
python tools/acceptance/run.py WaylandDecoration
python tools/acceptance/run.py WaylandDecoration --negative-control
python tools/acceptance/run.py WaylandIME
python tools/acceptance/run.py WaylandIME --negative-control
python tools/acceptance/run.py WaylandGPUGeometry
python tools/acceptance/run.py WaylandGPUGeometry --negative-control
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandDropContract -v
python tools/acceptance/run.py WaylandDrop
python tools/acceptance/run.py WaylandDrop --negative-control
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandClipboardContract -v
python tools/acceptance/run.py WaylandClipboard
python tools/acceptance/run.py WaylandClipboard --negative-control
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandSeatContract -v
python tools/acceptance/run.py WaylandSeat
python tools/acceptance/run.py WaylandSeat --negative-control
python tools/acceptance/run.py WaylandBuffers
python tools/acceptance/run.py WaylandBuffers --negative-control
# With an actual Wayland compositor (including a CI Weston headless backend):
VOA_WAYLAND_DESKTOP=1 go test -tags nativewayland -run '^TestWayland(Desktop|DesktopCSD|NativeCPUDesktop|AutomaticDesktop)$' -v ./internal/platform/wayland ./internal/platform
```

The C fixture runs the same configure, slot selection, release, damage catchup,
scale and wake code, with explicit memory-backed slots and injected protocol
events. It is not evidence of an actual compositor connection. The real
compositor gate exercises twelve real buffer commits, compositor release
callbacks, Voa CPU raster readback and client resize; physical display,
interactive resize/seat input, monitor transitions and compositor scanout remain
separate acceptance requirements.

Protocol sources: [Wayland client API](https://wayland.freedesktop.org/docs/html/apb.html)
and wayland-protocols 1.44 (XDG shell, viewporter, fractional scale, XDG decoration, text-input-v3).
The generated client declarations/private protocol code retain upstream notices.
To regenerate use `wayland-scanner client-header` and `private-code` on the
corresponding installed XML, then restore the Linux/nativewayland Go build constraint
on each C source. No scanner is required for normal builds.
