# Popup, preference and platform behavior foundations

Workspace-independent native behavior implementations inspired by the public
[UI SDK behavior inventory](https://ui-sdk.dev/docs/core/behaviors) (22 December
2026). These APIs run on Voa's owning application thread unless a storage
implementation is documented thread-safe. No TypeScript code has been copied.

## Popups and layers

| UI SDK behavior/helper | Voa implementation |
| --- | --- |
| createPopup, popupState, popupTrigger, popupContent, popupClose | NewPopup[T], Open, Toggle, Close, FinishOpen, FinishClose, IsOpen, Mounted. Animation completion must present the current generation; stale completions are rejected. |
| popupTitle, popupDescription, popupArrow, popupBackdrop, popupViewport, popupSlots | Popup.Parts generates role, stable slot IDs, accessible relationship descriptors, mounted/open and inert flags. Actual semantics must be exposed by the native view adapter. |
| position | PositionPopup places native logical rectangles, supports the four sides, alignment, RTL, gap and viewport padding, opposite-side flip, viewport clamping, local arrow coordinates and explicit clipping flag. |
| bindLayer, bindPersistentLayer, isDismissal | LayerStack, Push, Remove, Persist (reference-counted release), AllowsTarget, Escape, OutsidePress, IsDismissal. The input adapter must route consistently through the layer stack. |
| popup presets and controllers | ConfigForPopup (popover, dialog, tooltip, hover card, sheet), PopupController[T] typed result receipt with generation token and exactly-once completion. |
| supportsTopLayer | PlatformCapabilities.SupportsTopLayer, explicitly reported by the backend. Native overlay compositing is separate. |

Example:
```go
p := behavior.NewPopup[string](behavior.ConfigForPopup(behavior.PopoverPreset))
generation := p.Open("details", "item-7", "item-7")
placement := behavior.PositionPopup(
    behavior.Rect{X: 50, Y: 80, W: 150, H: 36},
    behavior.Point{X: 240, Y: 200},
    behavior.Rect{X: 0, Y: 0, W: 720, H: 480},
    behavior.PositionOptions{Side: behavior.SideBottom, Align: behavior.AlignStart, Gap: 6, Padding: 8},
)
// Render popup at placement.Rect, then acknowledge actual entrance completion.
p.FinishOpen(generation)
```
Placement does not automatically subscribe to resize/scroll, prevent popup
content overflow, or trap focus. Connect to the viewport/window adapter and
focus scope; if Clipped is true consider scrolling, a sheet or a smaller content
size. Trigger/content parts are descriptors, not DOM elements.

## Preferences, storage and platform

| UI SDK behavior/helper | Voa implementation |
| --- | --- |
| createPreference | NewPreference[T], Set, Value, Subscribe, Snapshot: validated options, persist before publication, unsubscribe and serial notifications. |
| createColorScheme, colorSchemeOf | NewColorScheme, Preference, Resolved, SetSystem, Subscribe: explicit light/dark/system, with system preference injected by native adapter. |
| preferencesScript | Preference.Snapshot before first paint. |
| createPointerKind, pointerKindOf | NewPointerPreference, Current, Update: native input adapter supplies pointer/hover info. |
| createLocalStorage | FileStore in an application-owned explicit directory; hashed keys, temp file write/sync and atomic rename. No browser storage read. |
| createSessionStorage | MemoryStore: copy-on-read/write, process/session lifetime under caller control. |
| createCookieStorage | Not applicable to native applications without an HTTP context. The PreferenceStore interface permits an application-owned adapter if needed; Voa does not access web cookies. |
| announce, prepareAnnouncements | PrepareAnnouncements, Announcer.Announce: emits typed polite/assertive messages via explicit platform callback. Actual screen-reader delivery requires OS bridge. |
| isRTL | IsRTL: common RTL languages/script resolution; not Unicode bidi layout. |
| matchesShortcut, formatShortcut, ariaKeyshortcuts | MatchChord, DisplayShortcut, AccessibleShortcut: explicit platform mod key, exact modifier matching, display/accessibility string. |
| bindViewport, bindAvoidKeyboard, matchesSheet | NewViewportTracker, Update/Subscribe, AvoidKeyboard, MatchesSheet: native logical viewport data, keyboard collision translation, responsive size threshold. |

Platform adapters still need to report the actual OS scheme/insets, pointer
device/hover state and announce via the native accessibility framework. The
library deliberately does not claim these bridges, browser events, cookies or
mobile OS testing. FileStore protects values from traversal via hashed names; its
directory must be application-owned (not a hostile directory). Atomic rename
prevents partial JSON in ordinary process failures; full power-loss durability
on every filesystem is not guaranteed. No multi-process transactional merge or
encrypted credential storage; use a separate secret store for credentials.

Tests cover popup stale completions, typed result cancellation, semantic parts,
collision flip/clamp/RTL, modal layer and persistent target lifecycle, exact
shortcut matching, disabled dismissal, preferences validation, failed-persist
rollback, reentrant notification ordering, storage lifecycle/aliasing, scheme
and viewport notifications, keyboard avoidance, and explicit announcement sink.
