# Voa behavior suite

Voa now has an application-thread-owned Go interaction core inspired by the
[UI SDK's All Behaviors catalogue](https://ui-sdk.dev/docs/core/behaviors),
consulted 22 December 2026. It is not a TypeScript/DOM port, drop-in compatibility,
or one native widget per helper. The catalogue includes 136 named entries
(controllers, utility functions, semantic helpers and platform contracts);
`behavior/catalogue.json` maps every entry to an equivalent, adapter contract,
or explicit not-applicable entry. No runtime JS dependencies.

Read the family guides in behavior/:
- FOCUS.md — keyed focus, spatial/grid navigation, keyboard shortcuts, selection, ranges, lasso, clipboard text conversion.
- DRAG.md — drag/capture intent, transfer, tree reorder, autoscroll, move, resize, hold, swipe, spans, preview.
- LISTS.md — fuzzy search, text history, virtual rows, inline edit, trees and aggregate checks.
- MOTION.md — lifecycle/presence, spring and gestures, pan/zoom, connection graph.
- POPUPS.md — popup placement and generations, layers, preference storage, platform/viewport contracts.
- CHANGES.md — controlled changes, commit/cancel, typed primitive definition, selective parts, history, opt-in agent bridge.

## Real native integration

The kitchen gallery now uses shared roving focus for Radio/Tabs/Select (one tab
stop per group, arrows move, Select confirms on Enter), timestamped typeahead,
aligned collision-aware anchored select layers, and shared drag threshold/
capture-intent/commit with Escape to cancel slider edits. Drag runs within the
SDL window and focuses the control; real OS pointer capture outside the window
is not verified. Focus loss cancels the logical gesture. The select uses the
new pure placement engine with the existing focus scope (not the new stacked
layer lifecycle yet). The lab composes the same list+selection engine into two
pickers, mounts five nodes from 1,000 measured logical rows, and demonstrates
stable-key committed ordering. Reordering in the lab is button-triggered;
general native drag deployment is not complete.

The opt-in local semantic bridge registers only a selected checkbox and
dispatches the same control action as mouse/keyboard, carrying source and
reason. Explicit policy refusal and stale semantic references reject changes.
No remote tool server, arbitrary raw state writes, model call, or OS access.
Revision is conservative (view refreshes may invalidate references). No screen
reader integration claimed. Other behaviors are tested headless and available
for composition but are not all wired into actual native controls yet. The
existing separate scene-render-thread runtime passed its regression fixture;
the new gallery and bridge still run on the owning UI/app thread, not over the
unified mailbox.

## Verification

```sh
go test -race ./...
go vet ./...
go test -race -count=10 ./behavior ./ui
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/kitchen -capture artifacts/behavior-kitchen
SDL_VIDEODRIVER=offscreen go run -tags legacysdl -race ./cmd/behaviorlab -capture artifacts/behavior-lab
bash model/verify-controls.sh
bash model/verify-behavior-bridge.sh
```

50 named headless behavior tests passed plus UI tests and real SDL event
fixtures. TLA-ts explored 1,092 distinct states for the abstract agent/action
model, detected 2 planted faults (skipping stale-ref and permission checks).
Earlier control model 8 distinct states with three planted faults also passed.
This demonstrates the modeled invariants, not formal verification of all Go
implementation/platform behavior. Native captures use OpenGL on llvmpipe
(CPU-backed), not physical GPU performance.
