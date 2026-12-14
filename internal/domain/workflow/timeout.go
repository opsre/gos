package workflow

// Unix seconds. A timeout changes the GOS disposition, not the last
// provider observation. A late terminal response can still be reconciled.
func (p Plan) Timeout(r *Run, id, key string, now int64) error {
	if !p.matches(r) {
		return ErrInvalid
	}
	n := r.Nodes[id]
	a := n.Current()
	seconds := p.nodes[id].Failure.TimeoutSeconds
	if a == nil || a.ID != key || !n.Phase.InFlight() || a.TimedOutAt != 0 || seconds <= 0 || a.StartedAt <= 0 || now-a.StartedAt < int64(seconds) {
		return ErrBlocked
	}
	a.TimedOutAt = now
	n.Phase = Review
	return nil
}
