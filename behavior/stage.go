package behavior

import (
	"errors"
	"fmt"
)

// StageChange is only for reversible, in-memory state values. Effects external
// to the value setter are not rollback-safe. Stage/restore will refuse stale values.
type StageChange[T comparable] struct {
	Read  func() T
	Write func(T)
	Next  T
}

// StagedValues holds the prior values needed to roll back a group of edits.
type StagedValues[T comparable] struct {
	changes []StageChange[T]
	prior   []T
	done    bool
}

// ErrStageConflict indicates that an outside edit prevents a safe rollback.
var ErrStageConflict = errors.New("staged value changed outside transaction")

// StageChanges applies provisional values and returns a handle for committing or restoring them.
func StageChanges[T comparable](changes ...StageChange[T]) (*StagedValues[T], error) {
	for i, c := range changes {
		if c.Read == nil || c.Write == nil {
			return nil, fmt.Errorf("stage change %d has no read/write", i)
		}
	}
	s := &StagedValues[T]{changes: append([]StageChange[T](nil), changes...)}
	for _, c := range changes {
		s.prior = append(s.prior, c.Read())
	}
	for _, c := range changes {
		c.Write(c.Next)
	}
	return s, nil
}

// Commit accepts the provisional edits and releases the saved values.
func (s *StagedValues[T]) Commit() { s.done = true; s.changes = nil; s.prior = nil }

// Restore rolls back in reverse order only if every staged value still matches.
func (s *StagedValues[T]) Restore() error {
	if s.done {
		return nil
	}
	for _, c := range s.changes {
		if c.Read() != c.Next {
			return ErrStageConflict
		}
	}
	for i := len(s.changes) - 1; i >= 0; i-- {
		s.changes[i].Write(s.prior[i])
	}
	s.Commit()
	return nil
}
