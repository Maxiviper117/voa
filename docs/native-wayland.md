# Native Wayland CPU window and seat host (opt-in)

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
make run-studio BACKEND=wayland
# Or select the host directly:
VOA_WINDOW_HOST=wayland go run -tags nativewayland ./cmd/studio
```

This is explicitly opt-in until native input and GPU parity are verified.
Auto renderer uses native CPU here; explicit GPU fails rather than routing
through SDL/XWayland. Ordinary native Win32/XCB builds remain unchanged.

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
  server-side decoration where supported.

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

Client-side decorations, multiple independent seats, pen tablets,
compositor text-input/IME, clipboard, native drag/drop, accessibility and
Vulkan Wayland WSI require separate protocol integrations and tests. Direct
XKB text works with focused editors, but does not claim native IME support.
Native drop regions fail closed; clipboard requests explicitly fail until
the data-device slice. Physical input and cursor display remain unverified
in the restricted cloud; this is not yet full production platform parity.

## Verification

```sh
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandBufferContract -v
bash model/verify-wayland-buffers.sh
bash model/verify-wayland-seat.sh
go test -tags nativewayland ./internal/platform/wayland -run TestWaylandSeatContract -v
python tools/acceptance/run.py WaylandSeat
python tools/acceptance/run.py WaylandSeat --negative-control
python tools/acceptance/run.py WaylandBuffers
python tools/acceptance/run.py WaylandBuffers --negative-control
# With an actual Wayland compositor (including a CI Weston headless backend):
VOA_WAYLAND_DESKTOP=1 go test -tags nativewayland -run '^TestWayland(Desktop|NativeCPUDesktop)$' -v ./internal/platform/wayland ./internal/platform
```

The C fixture runs the same configure, slot selection, release, damage catchup,
scale and wake code, with explicit memory-backed slots and injected protocol
events. It is not evidence of an actual compositor connection. The real
compositor gate exercises twelve real buffer commits, compositor release
callbacks, Voa CPU raster readback and client resize; physical display,
interactive resize/seat input, monitor transitions and compositor scanout remain
separate acceptance requirements.

Protocol sources: [Wayland client API](https://wayland.freedesktop.org/docs/html/apb.html)
and wayland-protocols 1.44 (XDG shell, viewporter, fractional scale, XDG decoration).
The generated client declarations/private protocol code retain upstream notices.
To regenerate use `wayland-scanner client-header` and `private-code` on the
corresponding installed XML, then restore the Linux/nativewayland Go build constraint
on each C source. No scanner is required for normal builds.
