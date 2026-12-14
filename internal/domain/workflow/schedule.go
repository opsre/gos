package workflow

import "time"

// Advance computes the full ready set in topological order. No external
// operations occur here. Persist it with the event that made it possible.
func (p Plan) Advance(r *Run) error {
	if !p.matches(r) || len(r.Nodes) != len(p.order) {
		return ErrInvalid
	}
	for _, id := range p.order {
		n := r.Nodes[id]
		if n == nil {
			return ErrInvalid
		}
		if n.Phase != Pending {
			continue
		}
		ready := true
		for _, prev := range p.parents[id] {
			phase := r.Nodes[prev].Phase
			if !phase.Terminal() {
				ready = false
				continue
			}
			if phase != Success && phase != Skipped {
				n.Phase = Blocked
				ready = false
				break
			}
		}
		if ready {
			n.Phase = p.nodes[id].evaluate(r)
			// A skipped producer can satisfy ordering, but never a required
			// data slot. Do not leave an impossible claim ready forever.
			if n.Phase == Ready {
				if _, err := p.Resolve(r, id); err != nil {
					n.Phase = Blocked
				}
			}
		}
	}
	r.collectNotices()
	return nil
}

func (p Plan) Claim(r *Run, id string) (string, error) {
	return p.claimAt(r, id, time.Now().Unix())
}

func (p Plan) claimAt(r *Run, id string, now int64) (string, error) {
	if now <= 0 {
		return "", ErrInvalid
	}
	if !p.matches(r) || now < r.Start.NotBefore || r.Paused || r.CancelRequested || r.Nodes[id] == nil || r.Nodes[id].Phase != Ready {
		return "", ErrBlocked
	}
	in, err := p.Resolve(r, id)
	if err != nil {
		return "", err
	}
	key := r.begin(id, in)
	r.Nodes[id].Current().StartedAt = now
	return key, nil
}
