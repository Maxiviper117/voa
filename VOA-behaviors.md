# Voa: behavior-first roadmap

Reviewed Vercel Labs UI SDK (distinct from its AI SDK):
- https://ui-sdk.dev/
- https://github.com/vercel-labs/ui/blob/main/contributing/architecture.md
- https://ui-sdk.dev/docs/agents
- https://github.com/vercel-labs/ui/blob/main/tests/README.md

The transferable idea is to factor interactions into reusable headless functions rather than treating a finished component as the atom. Their web adapters are generic while logic lives in core. Voa can retain native rendering, utility styles, app/render isolation and signals, and strengthen the shared interaction layer.

Proposed package boundaries (do not make an enormous public DSL):
- behavior: toggle/state transitions, selection with stable keys, roving focus, popup positioning and dismissal, typeahead, pointer capture/drag, virtual range. Pure Go where possible, platform event adapter separate.
- primitive: typed options + binding + state/action contract + named slots. Checkbox/Switch share toggle; Radio/Tabs share roving focus; Select/Combobox/Command share selection, focus, typeahead and popup.
- view: existing native nodes, slots and styles; keep renderer and animation agnostic to component-specific actions.
- control/agent: opt-in, app-thread-only semantic snapshot and typed action dispatch. Explicit capability list; sensitive text redacted; external automation disabled by default. Revision/incarnation must match or return stale, never resolve by positional index; validate input and action policy; use the same behavior reducer for pointer, keyboard, accessibility and agent with origin/reason. Acknowledge actual state transition separately from renderer presentation. No raw state writes or unapproved OS actions.
- Native accessibility: bridge semantic roles, names, values and actions to OS platform APIs separately. A semantic tree does not imply real assistive-technology integration.

Suggested next slice: pure selection + roving focus + typeahead + popup models, use them to replace Select and construct ComboBox and CommandPalette from the same components. Model focus/reorder/disposal/stale action with TLA-ts. Test one behavior contract once across styled, unstyled, native keyboard and agent invocation; screenshot only visual acceptance. Add native accessibility acceptance, perf/readback and lifecycle regressions; then merge into unified App/Renderer protocol. Build a small opt-in in-process semantic automation fixture, not a network-accessible MCP endpoint. Only expose app-approved actions.
