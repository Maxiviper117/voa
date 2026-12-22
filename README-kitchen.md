# Voa primitives / kitchen sink

Native single-window interactive control gallery (no browser). Run:
```sh
go run ./cmd/kitchen
SDL_VIDEODRIVER=offscreen go run -race ./cmd/kitchen -capture artifacts/kitchen
go test -race ./...
go vet ./...
bash model/verify-controls.sh
```
Uses same SDL/OpenGL renderer, HarfBuzz glyph atlas and signal runtime as unified v6. The gallery runs on one owning thread while we stabilize the reusable controls; it does not yet export their entire input/focus protocol through unified's separate renderer-thread mailbox.

## API

```go
checked := scope.State(false)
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

Controls own signal bindings and roles; a focus scope routes native input by visible node identity and manages a single modal overlay. Controls include ActionButton, checkbox with optional indeterminate signal, switch, radio, text input, slider, ChoiceButton (tab), Disclosure, Select (modal choice popup), Dialog/Overlay. A select accepts arbitrary string choices, and is not yet an anchored non-modal combobox. Radio exclusivity uses a shared string signal. Radio group arrow navigation, slider dragging, full Unicode grapheme/caret editing, selection/IME, nested popovers, platform accessibility bridges and motion integration are future work. Current radio and tab controls support Tab and Space/Enter; slider supports pointer click and arrows. The application-level semantics are exposed in Go; no screen reader bridge tested. Complex components (data grid, virtual list, menus, tooltip, etc.) are not complete.

Styles resolve supported utilities by property and active semantic state. Precedence: structural baseline, visual defaults, theme, variant, instance. Within a layer, active variants are applied after base (more conditions first in precedence, equal specificity by source order). Higher layers can deliberately override lower-layer properties; use `focus-visible:ring-0` only with another visible focus treatment. Unstyled skips visual defaults but retains structural layout. Supported states: checked, indeterminate, disabled, hover, focus-visible, open; no complete Tailwind engine claim.

## Verified

Race tests, vet, actual SDL event injection (label clicks, repeat rejection, mixed, disabled, text, switch, radio, slider, tabs, disclosure, select, modal keyboard trap, shift-tab, background interaction block, Escape+restore). External updates reflected in toolkit state. Real PNGs captured from OpenGL using llvmpipe CPU fallback. Tiny TLA-ts state model (8 distinct baseline states) catches disabled activation, modal click-through and repeat activation mutations; abstract model only.

## Visual refinement

Defaults now use tighter space, normal-weight button text, stronger unchecked boundaries, smaller switch geometry, a visible slider thumb, and a left-aligned selection with a separately styled chevron. The slider supports `track` and `thumb` slots; Select supports `root`, `label`, and `indicator`. Dialog actions align right. Gallery cards derive row height from measured content rather than hardcoded heights.

The OpenGL mesh uses a half-pixel alpha coverage fringe with radius-dependent tessellation on rounded rectangles. An initial fixed 12-step fringe failed the existing busy-app frame-count fixture; adaptive segments passed it with 44 presentations, 27 distinct positions, zero glyph uploads, and resized reference pixels identical. These are offscreen Mesa llvmpipe results, not physical GPU benchmarks. Existing race, vet, UI and native control tests pass. Slider min/mid/max thumb position and select label/chevron alignment now have regression tests.
