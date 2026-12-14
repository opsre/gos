package workflow

import (
	c "gos/internal/domain/capability"
	"slices"
)

// Plan is derived, not a second editable copy of the template.
type Plan struct {
	app, hash string
	ref       c.Ref
	order     []string
	parents   Graph
	nodes     map[string]Node
	bindings  map[string]c.Binding
}

type Step struct {
	ID              string
	Requires        []string
	Capability      c.Ref
	BindingRevision string
}

func (v Version) Plan() (Plan, error) {
	s, err := v.unpack()
	if err != nil {
		return Plan{}, err
	}
	w := s.Workflow
	g, err := w.dependencies(s.Bindings)
	if err != nil {
		return Plan{}, err
	}
	order, err := g.order()
	if err != nil {
		return Plan{}, err
	}
	nodes, _ := w.index()
	return Plan{w.App, v.hash, w.Ref, order, g, nodes, s.Bindings}, nil
}

func (p Plan) Steps() []Step {
	steps := make([]Step, 0, len(p.order))
	for _, id := range p.order {
		steps = append(steps, Step{id, slices.Clone(p.parents[id]), p.nodes[id].Capability, p.bindings[id].Revision()})
	}
	return steps
}

func (p Plan) Binding(id string) c.Binding { return p.bindings[id].Clone() }
func (p Plan) matches(r *Run) bool {
	return r != nil && p.hash != "" && p.hash == r.PlanHash && p.app == r.Start.App && p.ref == r.Definition
}
