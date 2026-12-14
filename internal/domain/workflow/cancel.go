package workflow

func (r *Run) Finished() bool {
	for _, n := range r.Nodes {
		if !n.Phase.Terminal() {
			return false
		}
	}
	return true
}

// Cancel never invents a terminal state for an in-flight operation.
// Reconciliation continues even when an executor has no cancel feature.
func (r *Run) Cancel() error {
	if r.CancelRequested || r.Finished() {
		return ErrConflict
	}
	r.CancelRequested = true
	for _, n := range r.Nodes {
		if n.Phase == Pending || n.Phase == Ready {
			n.Phase = Cancelled
		}
	}
	return nil
}
