package workflow

import (
	"maps"
	"slices"
)

func (in Inputs) Clone() Inputs { return Inputs{maps.Clone(in.Values), slices.Clone(in.Pins)} }

func (p Plan) Resolve(r *Run, id string) (Inputs, error) {
	if !p.matches(r) || r.Nodes[id] == nil || r.Nodes[id].Phase != Ready {
		return Inputs{}, ErrBlocked
	}
	n := p.nodes[id]
	in := (Inputs{Values: n.Values, Pins: n.Pins}).Clone()
	if in.Values == nil {
		in.Values = map[string]string{}
	}
	for _, wire := range n.Wires {
		src := r.Nodes[wire.From]
		if src == nil {
			return Inputs{}, ErrInvalid
		}
		if src.Phase == Skipped {
			continue
		}
		if src.Phase != Success || src.Current() == nil {
			return Inputs{}, ErrBlocked
		}
		out := src.Current().Outputs
		if val, ok := out.Values[wire.Output]; ok {
			in.Values[wire.Input] = val
			continue
		}
		for _, pin := range out.Pins {
			if pin.Input == wire.Output {
				pin.Input = wire.Input
				in.Pins = append(in.Pins, pin)
				break
			}
		}
	}
	if err := p.bindings[id].Definition.Inputs.ValidateValues(in.Values, in.Pins); err != nil {
		return Inputs{}, err
	}
	return in, nil
}
