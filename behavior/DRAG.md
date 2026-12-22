# Voa headless drag, move and resize behaviors

Primary reference: [UI SDK behavior catalogue](https://ui-sdk.dev/docs/core/behaviors). This is an independently implemented native Go adaptation, not a source port or API-compatible TypeScript clone. These are app-thread state machines: no DOM, global pointer listeners, OS captures or overlay rendering are invoked. Render from the draft; publish accepted changes on release/drop. A native input adapter must supply pointer identity, capture/release events, keyboard mapping and cancellation on focus/window loss.

| UI SDK helper | Voa implementation |
| --- | --- |
| bindDrag, dragThreshold | NewDrag, DragThreshold (3 pixels), Press/Move/End/Cancel with DragEvent flags (Capture, Release, ConsumeClick). Call Move once per frame if coalescing is desired. |
| createReorder, reorderMessage | NewReorder, Grab/Place/Step/Drop/Cancel/Move, ReorderMessage |
| createTreeReorder, subtreeEnd, treeReorderMessage | NewTreeReorder, Grab/Place/Step/Drop/Cancel, MoveTreeSubtree, SubtreeEnd, TreeReorderMessage. Flat preorder keys/depth; clamped nesting, reject cycles and prevent unrelated parent changes. |
| createTransfer, transferMessage | NewTransfer, Grab/MoveTo/Step/Drop/Cancel/Move, rule callback, TransferMessage |
| bindDragPreview | NewDragPreview, Update/Close with offset rectangle to render above the native UI |
| createAutoScroll | NewAutoScroll, Update/Step/StepNested/Stop, per-axis innermost-first clamped scrolling and deterministic elapsed-time speed |
| settleDraft | SettleDraft/Value/Cancel with external equality and explicit deadline; no asynchronous timer |
| createMove, moveMessage | NewMove, Begin/MoveBy/Nudge, Preview.Commit or Cancel, MoveMessage. Snapping and bounds |
| createResize, resizeMessage | NewResize, Begin(edge)/By/Nudge, Preview.Commit or Cancel, ResizeMessage. Anchor opposite edges, minimum/maximum sizes, bounds and snaps |
| createSwipeActions | NewSwipeActions, Begin/By/Release/Cancel/Close, open offset or full-swipe action result |
| bindHold, bindRepeat | NewHold and NewRepeat with caller timestamps, Tick emits due action count (capped after stall), Release/Cancel |
| createArea | Area.At and Position, stepped and clamped axes, optional inverted y |
| createSpans, stackSpans, isSpanFree, spansMessage | NewSpans, Begin/Draw/Move/Resize/Delete/Drop/Cancel; StackSpans interval lanes, IsSpanFree half-open overlap and SpansMessage |
| createPreview | NewPreview generic comparable-value transaction, Begin/Try/Value/Commit/Cancel |

Reorder.Place and Transfer.MoveTo take final post-removal zero-based indexes. The stable keys are strings, unique across transfer lists. TreeReorderRow is a distinct reorder representation from tree collection. Bounds and coordinates share behavior.Point and behavior.Rect. Read snapshots are cloned to avoid aliasing.

The implementation supplies deterministic state and geometric outputs. It does **not** claim native platform capture, keyboard event mapping, a screen reader bridge, native OS drag-and-drop, touch arbitration, pointer lock, focus recovery automatically, or renderer/thread integration. Announcement helpers return plain English text for the caller to localize/announce. Spans implement numeric ranges and explicit track IDs, not date localization or UI hit-testing. These APIs are intentionally small and native-oriented; browser-sized option surfaces are not implied.

Tests cover click/drag distinction, capture ownership, cancel and failed/cyclic moves, subtree parent retention, cross-list restrictions, scroll limits, preview settlement, bounds/snapping, resize anchoring, swipes, hold repeat timing, area mapping, range collisions, lane stacking and no-op commits. 
