package workflow

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
)

type Event struct {
	ID          string
	Queried     e.Reference
	Observation e.Observation
	Outputs     Inputs
	Retryable   bool
}

// Apply only accepts authenticated, normalized executor events. An exact
// replay is a no-op, including for an older attempt. Reusing the key with
// changed evidence or pushing a different terminal event is a conflict.
func (p Plan) Apply(r *Run, id string, event Event) (bool, error) {
	if !p.matches(r) || r.Nodes[id] == nil || !d.ValidID(event.ID) {
		return false, ErrInvalid
	}
	data, err := json.Marshal(event)
	if err != nil {
		return false, ErrInvalid
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(data))
	n := r.Nodes[id]
	for i := range n.Attempts {
		a := &n.Attempts[i]
		if a.ID != event.Queried.Attempt {
			continue
		}
		if prev := a.Events[event.ID]; prev != "" {
			if prev != fingerprint {
				return false, ErrConflict
			}
			return false, nil
		}
		if a != n.Current() {
			return false, ErrConflict
		}
		if event.Retryable {
			err = p.ObserveFailure(r, id, event.Queried, event.Observation, true)
		} else {
			err = p.Observe(r, id, event.Queried, event.Observation, event.Outputs)
		}
		if err != nil {
			return false, err
		}
		if a.Events == nil {
			a.Events = map[string]string{}
		}
		a.Events[event.ID] = fingerprint
		return true, nil
	}
	return false, ErrConflict
}
