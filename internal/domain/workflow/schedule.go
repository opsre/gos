package workflow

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
		}
	}
	return nil
}

func (p Plan) Claim(r *Run, id string) (string, error) {
	if !p.matches(r) || r.Nodes[id] == nil || r.Nodes[id].Phase != Ready {
		return "", ErrBlocked
	}
	n := p.nodes[id]
	in := Inputs{Values: n.Values, Pins: n.Pins}
	if err := p.bindings[id].Definition.Inputs.ValidateValues(in.Values, in.Pins); err != nil {
		return "", err
	}
	return r.begin(id, in), nil
}
