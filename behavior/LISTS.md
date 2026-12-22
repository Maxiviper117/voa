# Lists, trees and text behavior mappings

Inventory: [UI SDK: All Behaviors](https://ui-sdk.dev/docs/core/behaviors) (documentation consulted 2026-12-22). Independent Go implementation with Voa-owned, application-thread controllers; no DOM or external runtime.

| Upstream concept | Voa equivalent |
| --- | --- |
| createInputHistory | NewInputHistory + Push, Previous, Next, Reset, Entries |
| isTypeaheadKey, isComposing | IsTypeaheadKey, IsComposing on TextKey, with modifiers and composition supplied by native input |
| labelOf | LabelOf explicit accessible/visible/fallback name |
| pageLocale, userLocale, toLocale | PageLocale, UserLocale, ToLocale injected configuration; normalizes common POSIX/BCP-47 tags, does not consult OS or full registry |
| fuzzyScore | FuzzyScore deterministic subsequence + adjacency/prefix/word-boundary score, case-folded |
| matchRanges, matchSegments | MatchRanges and MatchSegments; half-open Unicode rune offsets, not grapheme clusters or UTF-8 bytes |
| createListbox | NewListbox + SetOptions, SetQuery, Move/Home/End, Highlight, Choose; stable keyed options, disabled/hidden behavior |
| createVirtualizer | NewVirtualizer + SetRows, Window, ScrollTo; variable measured heights; prefix sums and binary-searched visible range; count-based overscan |
| createStickToBottom | NewStickToBottom + OnScroll, ContentChanged, Follow; follows only when close to previous bottom |
| bindScrollPicker | ScrollPicker.Pick/Snap; caller provides scroll position and measured viewport; no native scroll interception |
| createInlineEdit | NewInlineEdit + Begin, SetDraft, Commit(validate), Cancel, SetValue; rejects lost-update conflicts |
| createTreeCollection, treeDataNodes, treeFromPaths, visibleTreeRows | NewTreeCollection, TreeDataNodes, TreeFromPaths, VisibleTreeRows/VisibleRows, Node/Parent/Children/Level; rejects duplicate IDs, missing parents and cycles |
| treeCheckedStates, toggleTreeChecked | TreeCheckedStates, ToggleTreeChecked; selected leaf IDs form the normalized value, branch aggregate derived, disabled subtree preserved |

Current limitations: Voa deliberately exposes pure Go functions and state machines rather than browser bindings. Renderer must supply real IME composition events, locale and accessible names, rendered measurements and scrolling. Matching is Unicode simple folding/subsequence, not locale collation, accent transliteration or grapheme segmentation. Native accessibility bridge, actual scroll animation, and OS keyboard integration are separate. Virtualizer updates rebuild all offsets (O(n)); windows use O(log n + visible count), and lookup by key is linear in this release. ScrollPicker does not add virtual edge padding to center first/last items. Tree input order determines sibling order; disabled leaf state contributes to aggregate, but branch toggles inspect only eligible leaves so a partial disabled subtree never prevents toggling enabled descendants back off. Tree paths are relative, normalized slash paths; labels can be renamed independently of IDs.
