package execution

import "slices"

func (s State) Terminal() bool { return s == Succeeded || s == Failed || s == Cancelled }

// Merge is pure. A confirmed terminal observation is immutable. Changing a
// queue reference into a build is legal only from the exact queried cursor.
func Merge(previous Observation, queried Reference, next Observation) (Observation, error) {
	if previous.Ref != queried || queried.Attempt == "" || queried.BindingRevision == "" || next.Ref.Attempt != queried.Attempt ||
		next.Ref.Operation != queried.Operation || next.Ref.BindingRevision != queried.BindingRevision || next.Ref.ID == "" {
		return previous, ErrReference
	}
	if previous.State.Terminal() {
		if next.Ref != previous.Ref || next.State != previous.State {
			return previous, ErrConflict
		}
		return previous, nil
	}
	if next.Ref != queried && (previous.State != Queued && previous.State != Uncertain || next.State != Running) {
		return previous, ErrReference
	}
	switch next.State {
	case Running, Succeeded, Cancelled, Failed, Uncertain:
	case Queued:
		if previous.State == Running {
			return previous, ErrConflict
		}
	default:
		next.State = Uncertain
	}
	next.Steps = slices.Clone(next.Steps)
	return next, nil
}
