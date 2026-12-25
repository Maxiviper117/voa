# Native desktop window hosts

This slice moves CPU window ownership out of SDL without changing the
application program, scene, layout or Voa rasterizer.

```mermaid
flowchart LR
    Actor["app.Program / actor"] -->|"scene publication + wake"| Loop["owner-thread render loop"]
    Host["Win32 / X11 host"] -->|"ordered input + lifecycle"| Loop
    Loop -->|"typed input"| Actor
    Loop --> Raster["Voa retained CPU renderer"]
    Raster --> Surface["DIB / MIT-SHM presenter"]
    Surface --> Host
    SDL["SDL host + GPU or CPU fallback"] -. "alternative" .-> Loop
```

The host interface isolates window lifetime, metrics, input pumping, redraw,
suspension and advisory frame wakeups. Ordinary builds have no SDL symbols
or linked SDL libraries. Native Vulkan is available with `nativevulkan`; the
SDL2 and SDL3 hosts remain explicit legacy comparison adapters.

| Mode | Behavior |
| --- | --- |
| Unset, ordinary build | Win32/XCB, or native Wayland if compiled and detected; own CPU rendering; qualified native Vulkan if compiled |
| `VOA_WINDOW_HOST=native` | Native host required, prefers Wayland on a detected session when compiled, X11 fallback if available, no SDL fallback |
| `VOA_WINDOW_HOST=wayland` | Strict native Wayland (nativewayland build tag) |
| `VOA_WINDOW_HOST=x11` | Strict native X11 on Linux |
| `VOA_WINDOW_HOST=auto` | Native GPU/CPU selection; SDL fallback only when a legacy adapter is compiled |
| `VOA_WINDOW_HOST=sdl` | Explicitly requires `legacysdl` or `sdl3gpu` |

GPU policy requires a supported GPU backend and never silently selects CPU.
An explicit SDL presenter requires a legacy build. Startup fallback in legacy
comparison builds is transactional; failed native resources are destroyed before
opening another host. Vulkan qualification failure under Auto keeps an already
owned native window for CPU rendering, including inherited Wayland sockets.
GPU device loss can recover to CPU on the same host under Auto; connection
failure is surfaced rather than silently rehosting.

Desktop acceptance is still pending; ordinary unit tests may explicitly
construct the native C host fixture and memory target, which never substitutes
for a real desktop at startup.

## Implementation

- Win32 creates a per-owner window class and HWND, establishes per-monitor v2
  DPI awareness on the locked owner thread, handles WM_SIZE, WM_PAINT,
  WM_DPICHANGED, WM_DISPLAYCHANGE, minimization/restoration and close.
  WM_ENTERSIZEMOVE starts a timer so animation and redraw can continue within
  the modal loop; posted publication wakes also reach the window procedure.
  WM_PAINT validates the update region; the guarded render callback draws
  through Voa's existing DIB presenter. No recursive event pump.
- X11 creates its own XCB window and negotiates WM_DELETE_WINDOW. It processes
  expose, configure, map/unmap, focus, display resource and RandR changes.
  Xft.dpi supplies the desktop logical scale; the overlapping RandR CRTC
  supplies refresh rate when valid timing is available. It uses a pollable
  nonblocking pipe for cross-thread publications and a separate connection
  for MIT-SHM presentation, so completion fences cannot swallow input.
- The same Go monotonic frame clock and pacer serve all hosts. Unknown display
  refresh falls back to the existing pacer default.
- Native lifecycle pumping retains ordered input in an owner FIFO. Only
  contiguous motion can coalesce on a latest-motion read. A capacity or
  connection failure surfaces as an error, not a lost key or release.
  Shutdown serializes producer wake posts with host destruction.
- Win32/XCB native keyboard, pointer, clipboard, receive-only drag/drop and
  committed IME bridge use the same actor input contract. The native
  [Wayland host](native-wayland.md) adds XKB/Compose, touch, data-device
  exchange, text-input-v3 and client-side window chrome. Native accessibility,
  drag initiation and full physical desktop acceptance remain separate work;
  Android and macOS need their own host adapters.

Native APIs: [Win32 window messages](https://learn.microsoft.com/en-us/windows/win32/winmsg/windows),
[WM_PAINT](https://learn.microsoft.com/en-us/windows/win32/gdi/wm-paint),
[Win32 message queues](https://learn.microsoft.com/en-us/windows/win32/winmsg/about-messages-and-message-queues),
[Xorg communication](https://www.x.org/guide/communication/).

## Verification

```sh
go test ./internal/platform -run '^TestWindowHostContract$' -v
bash model/verify-window-host.sh
python tools/acceptance/run.py WindowHost
python tools/acceptance/run.py WindowHost --negative-control
```

The deterministic contract uses the real host FIFO, native wake pipe/event,
callback guard, metrics/renderer integration and actual Voa rasterizer on a
memory target. It exercises 20 live resize samples with exact readback,
retained glyph generations, seven ordered control events, queue growth,
wake coalescing, suspension and closure. The bounded TLA model checks
ordered delivery, callback non-reentrancy, suspension and wake teardown;
four planted faults must fail. AgNesse reads the freshly measured results.

Actual desktop acceptance is intentionally separate, and fails if no native
host or compatible target can open. With a real visible X11 desktop supporting
MIT-SHM or a Win32 desktop:

```sh
VOA_HOST_DESKTOP=1 go test -count=1 ./internal/platform -run '^TestNativeWindowHostDesktop$' -v
```

On PowerShell set `$env:VOA_HOST_DESKTOP = '1'` before running the Go command.
The test compares actual drawable pixels against the Voa framebuffer at ten
sizes and exercises native wait/wake. It does not substitute for a manual
Win32 modal border drag, monitor transition or physical keyboard/IME test.

Linux build prerequisites include `libxcb-randr0-dev libxcb-xkb-dev libxcb-xinput-dev libxcb-imdkit-dev libxkbcommon-dev libxkbcommon-x11-dev xkb-data` in addition to
`libx11-dev libxcb1-dev libxcb-shm0-dev`. No new Windows runtime DLL is
introduced; Win32 uses User32/GDI32 and Windows 10+ DPI APIs. Native host is the default build; real desktop acceptance remains a distinct gate.


## Layout-aware keyboard translation

Linux X11 uses libxkbcommon, its X11 integration and the installed XKB
keyboard database. Voa imports the server's real core keymap, subscribes to
XKB keyboard/map changes, and translates each key using the captured effective
modifier and layout bits from that event. This avoids racing a newer server
keyboard state against previously queued presses. Compose/dead-key sequences
commit Unicode only on completion; a mapping change or focus loss resets
pending composition and repeat tracking. Unconsumed Ctrl/Alt/Super shortcuts
do not produce text. Key navigation is kept separate from committed text.
Ordinary Portuguese input, Caps Lock + Shift, AltGr, numeric keypad,
multiple layout groups, and repeated keys are checked headlessly using the
same XKB translator and C FIFO used by the native host.

Win32 continues to use the active Windows keyboard layout via TranslateMessage
and WM_CHAR, ignores dead-character notifications, decodes surrogate pairs
without leaking invalid scalars, and accepts WM_UNICHAR. Keyboard-language and
focus changes reset Voa's surrogate decoder. Windows owns dead-key state.
Native IME and clipboard are described below. Universal shortcuts and
real desktop event acceptance are separate milestones; neither the headless XKB
fixture nor the UTF-16 fixture establishes real desktop behavior.

```sh
go test -count=1 ./internal/platform -run '^TestNativeKeyboard'
bash model/verify-native-keyboard.sh
python tools/acceptance/run.py NativeKeyboard
python tools/acceptance/run.py NativeKeyboard --negative-control
```

The Linux fixture requires `xkb-data`. The model checks five injected
state/commit faults; it does not model the external XKB/Win32 implementations.

## Pointer contacts and system cursors

The native host tracks contact identity and lifecycle before input reaches the
ordered FIFO. ControlInput carries PointerID, PointerType, and Primary
(zero type remains compatible with SDL and synthetic events). On a normal
release, the host retires the contact before OS capture-change notifications.
On cancellation/focus loss/unmapping, it retires the contact and emits kind 11
once; subsequent stale releases are discarded. Adjacent motion only coalesces
for the same contact and primary status. Existing controls handle one primary
contact at a time; secondary contacts remain visible to low-level input
consumers and are not silently promoted into a click or drag.

Win32 uses SetCapture for mouse input, WM_POINTER messages for touch and pen,
and capture loss/cancellation messages. It suppresses promoted mouse duplicates
from touch/pen. X11 negotiates XInput2; on XI 2.2 it selects direct touch
events alongside pointer events, retains emulated wheel input and discards
duplicate pointer-emulated touch input. If XI2 is unavailable the primary
core mouse path remains available. X11 currently classifies ordinary XI2
pointer devices as mouse (no per-device stylus classification). Touch
contacts are independent; pinch/zoom and touch-scrolling gestures are not yet
part of existing control behavior. Horizontal/smooth wheel valuator and
non-primary mouse button actions remain separate from the existing primary
control contract.

Window.SetCursor is a render-thread platform API with twelve system cursor
shapes. The Win32 host uses shared system cursor resources; the X11 host
uses glyph cursors and frees retired resources. SDL fallback uses the same
shape enumeration; normal UI code can continue to use the default. Declarative
per-element cursor styling is a future UI feature.

```sh
go test -count=1 ./internal/platform ./ui -run '^TestNativePointer'
bash model/verify-native-pointer.sh
python tools/acceptance/run.py NativePointer
python tools/acceptance/run.py NativePointer --negative-control
```

The fixture tests the real shared C contact/FIFO implementation and cursor
selection contract, and the Go UI fixture exercises actual scrollbar
dragging. It does not validate native window-system traffic, OS resource
creation, touch hardware or monitor crossings. Check the desktop using
Kitchen with a short viewport: drag a scrollbar outside the window and
release, then interrupt a new drag through focus/capture loss and confirm
the release cannot activate an unrelated control.

## Clipboard text service (native Win32 and X11)

`ui.TextInput` supports Ctrl+A, Shift+arrow/Home/End selections, Ctrl+C,
Ctrl+X and Ctrl+V. The focus scope produces a one-shot `ClipboardRequest` on
an accepted input; the app actor receipts carry it to the locked window owner.
There is no clipboard I/O during startup, rendering, model projection or focus.
Cut changes the model only after the OS accepts ownership. Paste and cut
completion must match the request ID, editor instance, selection revision,
and the exact committed text. Focus changes cancel pending edits, including
focus-away/focus-back; model or caret changes invalidate them as well. TextInput
remains single-line: CRLF, LF, CR and tabs become spaces on paste, other control
characters and an edit exceeding the 256-rune bound are rejected atomically.
Empty clipboard text does not delete a selection.

```
explicit Ctrl+C/X/V → focus scope → actor validated receipt → window owner
   ← ordered result (request ID, success, bounded UTF-8) ← OS clipboard
                 → validated selection edit → typed model intent
```

Native Win32 uses CF_UNICODETEXT and caller-owned movable global memory until
SetClipboardData succeeds; clipboard contention is retried across event pumps
for at most 750 ms. X11 owns CLIPBOARD, answers TARGETS and UTF8_STRING, and
supports bounded incoming/outgoing INCR transfers (1 MiB UTF-8, eight concurrent
outgoing transfers, two-second absolute deadline). Each paste owns a unique
requestor window to isolate delayed selection notifications. Closing the host
releases pending transfers and owned native buffers. X11 selection persistence
after host exit depends on an external clipboard manager; no persistence is
claimed. The SDL compatibility host uses its clipboard API only on explicit
request while it remains available.

`ControlInput` now transports variable-sized owned text atomically rather than
splitting it into 31-byte events. The native FIFO caps a single payload at 1 MiB
and total queued payload memory at 4 MiB. This transport also prepares IME and
drop payloads. Native OS clipboard protocol acceptance is still required on a
real Win32/X11 session; the headless fixture uses isolated synthetic data only.
Rich clipboard formats, clipboard history, native drag/drop, full IME, the
legacy renderer-only editor fixtures and complex bidi selection geometry are
not part of this text slice.

```sh
go test ./behavior ./ui ./internal/platform ./app -run 'Clipboard|EditorSelection'
bash model/verify-native-clipboard.sh
python tools/acceptance/run.py NativeClipboard
python tools/acceptance/run.py NativeClipboard --negative-control
```

## Native external drag-and-drop (Win32 and X11)

External drops are explicit, typed application intents, not permission to read
files. A node accepts only the formats declared on its drop target. For example:

```go
zone := ui.Box("p-4 border rounded-lg", ui.Text("Drop documents here", ""))
c.DropTarget("documents", zone, app.DropFiles, func(d app.Dropped) Msg {
    return DocumentsDropped{Paths: d.Files} // inert paths, not file contents
})
```

`View.DropTarget` and `View.DropTargetAt` serve ordinary model-driven views;
`Controls.DropTarget` serves retained control trees and excludes background
regions when a modal is active. Use a new key for a different semantic target;
owner mounts, removal and format changes retire the generation. The renderer
publishes only currently presented clipped rectangles, with transformed
animated rows and deterministic paint order. Native hit testing is bounded to
256 active zones (virtualize larger collections). With no registered regions,
there is no drop-specific geometry traversal or native registration.

Win32 registers an OLE IDropTarget on the owner STA, advertises COPY only,
queries available CF_HDROP/CF_UNICODETEXT on entry, and retrieves data only on
Drop. STGMEDIUM is released using ReleaseStgMedium. The native COPY result means
the transfer was admitted to the ordered queue; the actor may subsequently
reject a stale target, so MOVE is never advertised. X11 implements XDND v3–5,
copy-only status, bounded type/action lists, direct and INCR selection transfers
with a unique reader, and sends XdndFinished success only after the exact actor
receipt. Rejected, expired or canceled transfers cannot be applied. Payloads
are capped at 1 MiB and 256 absolute paths; remote URLs, non-file URIs, bad
UTF-8 and malformed URI lists are rejected. The actor never opens a path.

Only the native Win32/X11 host advertises drop zones in this slice; SDL fallback
hosts leave the same view usable without native drop support. This is external
receive-only behavior, not a native outgoing drag source or an intra-app move
controller. Actual shell/file-manager drag acceptance needs a real desktop;
headless tests exercise the policy, payload, geometry and actor contracts.

## Native text input methods (Windows IMM32 and X11 XIM)

A focused, visible `ui.TextInput` in an `app.Program` controls scope publishes
an immutable editor session, edit generation and clipped shaped caret after
each successful presentation. This is independent from ordinary keyboard
layout and dead-key translation. The generation survives exact accepted
IME commits but changes on focus ABA, disable, remount, caret/selection
change, external model edits or reducer rejection/transformation. Serial
admission and single-line editor validation prevent replay or partial edits.
The application receives a normal typed value message, not the OS payload
or preedit. The native candidate and preedit windows are **OS-owned**; inline
composition rendering is not implemented in this slice.

```go
value := app.BindControl(c, func(m Model) string { return m.Name },
    func(value string) Message { return Rename{Name: value} })
name := ui.TextInput(c.Scope, "Name", value, ui.ControlOptions{})
// Register name in the app's FocusScope as usual.
```

```mermaid
flowchart LR
  Actor["Actor: focused editor + immutable generation"] --> Scene["Presented caret + session"]
  Scene --> Host["Win32 IMM / X11 XIM"]
  Host --> Preedit["Native candidate / preedit UI"]
  Host -->|complete result only| FIFO["Owned ordered UTF-8 payload"]
  FIFO --> Guard["Editor generation + serial + selection validation"]
  Guard -->|accepted intent| Reducer["Typed reducer"]
  Reducer --> Actor
```

Win32 positions the default composition and candidate window using IMM32 at
the actual shaped caret, associates the input context only when an editor
is available, and cancels on focus or input-language change. It reads the
entire `GCS_RESULTSTR` with strict UTF-16-to-UTF-8 conversion, removes
result flags before default preedit processing and suppresses
`WM_IME_CHAR` so the default procedure cannot synthesize a duplicate
`WM_CHAR`. The system owns ordinary layout translation.

X11 uses xcb-imdkit on the existing XCB connection. It negotiates the server's
supported styles, preferring OverTheSpot (position) and then Root
(server-owned composition). An inline-callback-only server is not supported
by this slice. The adapter negotiates UTF-8 or converts compound text,
correlates callbacks to the current input context, forwards unconsumed keys
to local XKB, places the candidate spot and retires obsolete contexts.
A bounded raw-key queue plus an ordered XIM reply boundary and the
application's receipt/presentation gate avoids dispatching the next queued
key into a pending edit. On disconnect/timeout, only unsent keys can fall
back to XKB, never events with unknown server outcomes. This requires
`libxcb-imdkit-dev` (system package); no SDL, GTK or Qt input method is used.

```sh
go test -count=1 ./ui ./app ./internal/platform -run 'Test(IME|NativeIME|XIMStyle)'
bash model/verify-native-ime.sh
bash model/verify-native-ime-queue.sh
python tools/acceptance/run.py NativeIME
python tools/acceptance/run.py NativeIME --negative-control
```

The headless native fixture does not emulate the actual IME service. Desktop
acceptance must exercise Windows Japanese/Chinese IME and a real Fcitx5 XIM
session (default OverTheSpot/Root), composition cancel/commit, mixed
Unicode, fast typing, candidate selection via keyboard/mouse, resizing/DPI,
focus changes mid-composition and server restart. No such actual OS exchange
is established by these headless tests. SDL compatibility and non-controls
template input paths are unchanged.
