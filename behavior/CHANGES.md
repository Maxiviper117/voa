# Changes, history, primitive slots, and agent bridge

Independent Go implementation informed by the documented UI SDK behavior inventory, not a JavaScript/DOM port. Mutable controllers are application-thread-owned. Value types should be immutable or copied by their caller.

| UI SDK documented helper | Voa implementation |
|---|---|
| createChange, sourceOf, isFocusFromKeyboard, withSource | NewChange, Request/Sync, ChangeDetails, SourceOf, KeyboardFocus, WithSource |
| createCommit | NewCommit, Begin/Update/Finish/Cancel |
| dispatch | Dispatch (decision callback before effect) |
| createUndoStack | NewUndoStack, Record/Undo/Redo with branch truncation and capacity |
| createController | Controller.Attach/Get with incarnation-safe detach |
| observe, elementOf | NewChangeObserver, Attach/Observe, Change.Observe, Primitive.ElementOf |
| definePrimitive | DefinePrimitive[S], typed state/reducers and named slots |
| idPart, elements | IDPart (base64url), BindPart/ElementOf/Elements; binding order supplied by adapter |
| openAttrs, checkedAttrs | OpenAttributes/CheckedAttributes return native semantic state |
| live, selects, direct | SlotSpec.Live/Select/Direct plus SlotUpdate flags; update independently |
| css | Existing Voa style slot resolver, no CSS serialization in native APIs |
| createAgent, agentTools, registerTools | NewAgent, Register/Snapshot/Query/Act, AgentTools/RegisterTools (in-process typed closures) |
| createHistory, describeEntry, stageChanges | NewHistory, Record/UndoSource, Agent.History, DescribeEntry, StageChanges/Restore/Commit |

## Agent safety contract

The bridge is not a network service and does not run models. App code explicitly registers visible component IDs and named actions, validators, and read functions. A nil policy denies actions. Only app-approved typed handlers receive arguments; no arbitrary evaluation. Request references have ID, incarnation, and revision. Re-registering an ID increments the incarnation, while observed semantic state changes and every attempted handler invocation advance revision. Use Touch(id) for an external change not represented in the read model or any state change that occurs and reverts between observations. The policy decision is followed by another state/identity check. Denied, invalid, hidden and stale actions never run their handlers.

The bridge strips declared sensitive top-level fields and can redact the whole label/value payload. App developers must correctly declare sensitive data (including nested values via the enclosing field), and avoid placing private values in IDs, roles, or action metadata. Action arguments and return values are not recorded in the action history. Failed handlers are reported as outcome unknown, not as a promise of rollback; replaying the old reference is rejected. Hidden parts do not appear in snapshots or an action result after hiding.

No native accessibility, remote agent exposure, OS input injection, actual DOM behavior, or external side-effect undo is claimed. State changes should use the same application-owned reducer from pointer, keyboard, accessibility, and agent paths. This layer is available for composition but does not by itself migrate existing Voa widgets.

## Controlled changes and undo

A controlled Request asks the app to accept a desired value; its owner applies Sync separately. A canceled request does not commit. Uncontrolled requests update synchronously and notify observers only upon actual value change. Callbacks should not mutate the same controller reentrantly. Controllers are single-owner; use the existing scene mailbox for cross-thread rendering.

StageChanges is explicitly for reversible in-memory values with pure, synchronous, infallible setters and distinct targets. Restore refuses to overwrite divergent values. It cannot roll back network/file/financial side effects, panics, or prove history for values mutated outside the observed state. ValueHistory.UndoSource refuses to revert a target with later edits; observers should mark or suppress undo entries to avoid recording normal history for the undo itself. It is not a generalized transactional app engine.

## Verification

The test suite covers controlled/uncontrolled/canceled requests, commits, observer unsubscribe, undo branch/limits, stale controller detach, staging conflict, source-specific undo, primitive selective slot notification and cleanup, snapshot redaction, deny/disabled/hidden/stale/invalid references, stale during policy review, and unknown outcome without replay. Run `go test -race ./behavior`.
