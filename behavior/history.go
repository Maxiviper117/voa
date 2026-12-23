package behavior

// HistoryRecord associates a value transition with its target and input source.
type HistoryRecord[T comparable] struct {
	Target        string
	Before, After T
	Source        InputSource
	Reason        string
}

// ValueHistory tracks edits across targets for source-specific undo.
type ValueHistory[T comparable] struct {
	Records []HistoryRecord[T]
}

// NewHistory creates an empty history of edits.
func NewHistory[T comparable]() *ValueHistory[T] { return &ValueHistory[T]{} }

// Record saves an applied edit only when a named target changed value.
func (h *ValueHistory[T]) Record(target string, v ValueChange[T]) bool {
	if target == "" || v.Status != ChangeApplied || v.Before == v.After {
		return false
	}
	h.Records = append(h.Records, HistoryRecord[T]{Target: target, Before: v.Before, After: v.After, Source: v.Details.Source, Reason: v.Details.Reason})
	return true
}

// UndoSource computes the most recent reversible edit by source. It refuses to
// rewind a target that was subsequently changed, even if its value happens to
// equal the recorded after value. Read/write must be pure state bindings.
func (h *ValueHistory[T]) UndoSource(source InputSource, read func(string) (T, bool), write func(string, T) bool) (HistoryRecord[T], bool) {
	if read == nil || write == nil {
		return HistoryRecord[T]{}, false
	}
	for i := len(h.Records) - 1; i >= 0; i-- {
		rec := h.Records[i]
		if rec.Source != source {
			continue
		}
		for _, later := range h.Records[i+1:] {
			if later.Target == rec.Target {
				return HistoryRecord[T]{}, false
			}
		}
		cur, ok := read(rec.Target)
		if !ok || cur != rec.After || !write(rec.Target, rec.Before) {
			return HistoryRecord[T]{}, false
		}
		h.Records = append(h.Records[:i], h.Records[i+1:]...)
		return rec, true
	}
	return HistoryRecord[T]{}, false
}
