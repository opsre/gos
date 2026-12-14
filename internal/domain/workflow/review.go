package workflow

import (
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
)

type ReviewRecord struct {
	Actor, Evidence string
	At              int64
	Reference       e.Reference
}

// Attach verified evidence, never a user-entered "success". The next
// transition must come from an authenticated observation of this execution.
func (p Plan) Attach(r *Run, id string, record ReviewRecord) error {
	if !p.matches(r) || !d.ValidID(record.Actor) || !d.ValidID(record.Evidence) || record.At <= 0 {
		return ErrInvalid
	}
	n := r.Nodes[id]
	a := n.Current()
	if a == nil || n.Phase != Review || record.At < a.Lease.Until || record.At < a.StartedAt {
		return ErrBlocked
	}
	ref := record.Reference
	if !ref.Matches(e.Request{Attempt: a.ID, Binding: p.bindings[id]}) || a.Observation.Ref.ID != "" && ref != a.Observation.Ref {
		return e.ErrReference
	}
	for _, old := range a.Reviews {
		if old.Evidence == record.Evidence {
			return ErrConflict
		}
	}
	a.Reviews = append(a.Reviews, record)
	if a.Observation.Ref.ID == "" {
		a.Observation = e.Observation{Ref: ref, State: e.Uncertain}
	}
	return nil
}
