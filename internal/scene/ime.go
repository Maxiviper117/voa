package scene

// IMECommitKind identifies a complete native input-method result. It must
// never be treated as ordinary typing or delivered to a different editor.
const IMECommitKind = 14

// IMEFocus is the immutable presented editor generation and shaped caret
// rectangle. Zero generation disables the platform input context.
type IMEFocus struct {
	Session, Generation, Revision, AcceptedSerial uint64
	Caret                                         Rect
	Surrounding                                   *IMESurrounding
	// Preedit is detached and only offered with opt-in surrounding context.
	Preedit *IMEPreedit
}

// BuildIMEFocus detaches the actor receipt and opt-in native query context.
// The renderer supplies a caret rectangle from the actually presented frame.
func (n *Node) BuildIMEFocus(caret Rect) IMEFocus {
	if n.Kind != "input" || n.IMEGeneration == 0 {
		return IMEFocus{}
	}
	f := IMEFocus{Session: n.IMESession, Generation: n.IMEGeneration, Revision: n.IMERevision, AcceptedSerial: n.IMEAcceptedSerial, Caret: caret, Surrounding: n.BuildIMESurrounding()}
	if f.Surrounding != nil && !f.Surrounding.Cropped && n.IMEPreedit != nil {
		p := *n.IMEPreedit
		f.Preedit = &p
	}
	return f
}
