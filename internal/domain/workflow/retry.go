package workflow

import e "gos/internal/domain/execution"

// ObserveFailure accepts a classification only from the trusted result
// adapter. Retry is decided before advancing the graph, never after the
// failure has propagated. Unknown submissions and rejections do not qualify.
func (p Plan) ObserveFailure(r *Run, id string, queried e.Reference, next e.Observation, retryable bool) error {
	if next.State != e.Failed {
		return ErrInvalid
	}
	if err := p.Observe(r, id, queried, next, Inputs{}); err != nil {
		return err
	}
	n := r.Nodes[id]
	n.Current().Retryable = retryable
	if !r.CancelRequested && retryable && len(n.Attempts) <= p.nodes[id].Failure.Retries {
		n.Phase = Ready
	}
	return nil
}
