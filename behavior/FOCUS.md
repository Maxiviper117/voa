# Focus and selection behaviors

Native-renderer-independent state controllers, owned on the application thread. Input is provided by the caller; adapters perform actual native focus, keyboard events, clipboard operations, and screen-reader notifications. No platform side effects.

| UI SDK behavior | Voa API |
|---|---|
| createRovingFocus | NewRovingFocus / SetItems / Set / Move / First / Last / TabStop |
| createGridFocus | NewGridFocus / Move / Set / SetBlocked / SetSize (logical cells, not just mounted cells) |
| byCell | ByCell (only sends old/new changed cell) |
| spatialMove | SpatialMove / RovingFocus.SpatialMove |
| nearestInDirection | NearestInDirection |
| createTypeahead | NewTypeahead / Push (caller-supplied time; Unicode case-insensitive prefix and repeated character cycling) |
| createFocusRecovery | FocusRecovery |
| keepFocus | KeepFocus (same-key preservation across collection changes, fallback on removal) |
| inputHints | InputHints (native field metadata) |
| registerShortcut | ShortcutRegistry.Register / Dispatch / unregister closure |
| createSelection | NewSelection / Select / Set / Clear / SelectAll / SetItems (one/many + Shift/Toggle) |
| createLasso | NewLasso / Begin / Move / Keys / End / Cancel |
| createCellRange | NewCellRange / Extend / Contains / Count / Each |
| byCellRange | ByCellRange (rectangle subtraction, only affected cells notified) |
| cellRangeMessage | CellRangeMessage (English announcement text) |
| cellsToText | CellsToText (TSV with quoting) |
| textToCells | TextToCells (strict quoted TSV parser) |

Stable string keys must identify the same item through reorder; duplicate keys use first occurrence, empty keys are excluded. Roving focus skips hidden and disabled entries, keeps current key after reorder, and recovers to the nearest surviving index after removal or disabling. Selection retains hidden selected keys as long as they still exist in the collection, but excludes hidden items from new range and single-item actions. Grid coordinates are zero-based and callers can translate to stable row/column identities. Lasso is axis-aligned rectangle intersection. Shortcuts are exact modifier chords, newest enabled registration first; event composition/repeat/editor suppression defaults are explicit.

Typeahead uses Unicode lowercasing, not full ICU/locale-specific collation; platforms provide committed text and timestamps. Input hints and shortcut registration are core only. Binding them to actual OS focus, input mode, accessibility announcements, clipboard, and physical events is a separate adapter integration. Cell-diff callbacks run only for changed cells; callbacks should not mutate the collection being diffed.
