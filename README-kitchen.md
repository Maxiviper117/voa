# Voa primitives / kitchen sink

Native single-window interactive control gallery (no browser). Run:
```sh
go run ./cmd/kitchen
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/kitchen -capture artifacts/kitchen
go test -race ./...
go vet ./...
bash model/verify-controls.sh
```
## Explore the Kitchen Sink

The gallery opens on the original six panels. Collapse the left sidebar to
a narrow rail with two-letter shortcuts. Tab moves from the collapse button
to the selected page, then into its controls. Use the arrow keys, Home, End
or type a page name while the menu has focus. Switching pages preserves
edits. Reset restores preferences without resetting the menu or Behavior Lab.
When the window is shortened, the sidebar list and gallery scroll independently
with the mouse wheel or draggable scrollbar. The sidebar brand/toggle and
status footer stay fixed. Keyboard focus reveals offscreen controls; switching
pages resets the gallery scroll, and expanding the window clamps the offset.
SDL2 2.26+ carries the pointer position on each wheel event. Earlier SDL2
releases use the current mouse position when the wheel event is dequeued,
so rapid cross-pane motion is best on 2.26+.

Run `VOA_ACTOR_NATIVE=cpu go test ./demo/pages -run 'TestNativeKitchenScroll'`
to exercise native wheel events, scrollbar drag, clipping, resize, navigation
and actor delivery.

- **Explore** includes the gallery and a searchable [feature index](behavior/catalogue.json).
  Search for `createVirtualizer` and choose **Open example**. Each entry
  gives the Go equivalent, guide and support status. Headless controllers
  and platform contracts have reference pages.
- **Foundations** covers signals, typography, icons, colors, layout, style
  overrides and a scrubber for comparing motion curves.
- **Controls** includes buttons, text inputs, checkboxes, switches, radios,
  selects and slider drag cancellation.
- **Navigation** covers tabs, disclosure, modal dialogs and keyboard focus.
- **Behavior** includes a search picker, command palette, virtual list,
  reorder controls and permission-gated agent actions.

The [program](demo/pages/kitchen.go) owns navigation and preferences. The
[catalog](demo/pages/kitchen_catalog.go) composes [feature panels](demo/kitchen/)
with shared controls from [organisms](demo/organisms/). Only the active page
participates in the focus order. The native capture command exercises the
gallery, visits every destination and captures the collapsed rail.

## API

```go
// Read the model-backed value from the mounted preference bindings.
checked := settings.EmailAlerts
c := ui.Checkbox(scope, "Notifications", checked, ui.ControlOptions{
    Styles: ui.Styles{
        Theme: ui.Classes{"control": "rounded-md"},
        Variant: ui.Classes{"control": "checked:bg-blue-600 checked:border-blue-600"},
        Instance: ui.Classes{"control": "size-6 rounded-full border-2"},
    },
})
root := ui.Box("bg-white", c.Root)
focus := ui.NewFocusScope(root, c)
```

Controls own signal bindings and roles; a focus scope routes native input by visible node identity and manages a single modal overlay. Controls include ActionButton, checkbox with optional indeterminate signal, switch, radio, text input, slider, ChoiceButton (tab), Disclosure, Select (modal choice popup), Dialog/Overlay. Select uses an anchored popup. Radio and tab groups support arrow navigation. The slider accepts pointer drag, Escape cancellation and arrow keys. These examples exercise application-level semantics. They do not verify a platform screen reader bridge or IME support.

Styles resolve supported utilities by property and active semantic state. Precedence: structural baseline, visual defaults, theme, variant, instance. Within a layer, active variants are applied after base (more conditions first in precedence, equal specificity by source order). Higher layers can deliberately override lower-layer properties; use `focus-visible:ring-0` only with another visible focus treatment. Unstyled skips visual defaults but retains structural layout. Supported states: checked, indeterminate, disabled, hover, focus-visible, open; no complete Tailwind engine claim.

## Verified

Race tests, vet, actual SDL event injection (label clicks, repeat rejection, mixed, disabled, text, switch, radio, slider, tabs, disclosure, select, modal keyboard trap, shift-tab, background interaction block, Escape+restore). External updates reflected in toolkit state. Real PNGs captured from OpenGL using llvmpipe CPU fallback. Tiny TLA-ts state model (8 distinct baseline states) catches disabled activation, modal click-through and repeat activation mutations; abstract model only.

## Visual refinement

Defaults now use tighter space, normal-weight button text, stronger unchecked boundaries, smaller switch geometry, a visible slider thumb, and a left-aligned selection with a separately styled chevron. The slider supports `track` and `thumb` slots; Select supports `root`, `label`, and `indicator`. Dialog actions align right. Gallery cards derive row height from measured content rather than hardcoded heights.

The OpenGL mesh uses a half-pixel alpha coverage fringe with radius-dependent tessellation on rounded rectangles. An initial fixed 12-step fringe failed the existing busy-app frame-count fixture; adaptive segments passed it with 44 presentations, 27 distinct positions, zero glyph uploads, and resized reference pixels identical. These are offscreen Mesa llvmpipe results, not physical GPU benchmarks. Existing race, vet, UI and native control tests pass. Slider min/mid/max thumb position and select label/chevron alignment now have regression tests.
