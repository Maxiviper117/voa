package scene

// IMECommitKind identifies a complete native input-method result. It must
// never be treated as ordinary typing or delivered to a different editor.
const IMECommitKind = 14

// IMEFocus is the immutable presented editor generation and shaped caret
// rectangle. Zero generation disables the platform input context.
type IMEFocus struct {
	Session, Generation, Revision uint64
	Caret                         Rect
	Surrounding                   *IMESurrounding
}
