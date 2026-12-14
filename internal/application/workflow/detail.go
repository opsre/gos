package workflow

import (
	"context"

	ac "gos/internal/application/capability"
	ad "gos/internal/application/delivery"
	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

type Orders interface {
	Detail(context.Context, user.User, string, string) (ad.Detail, error)
}

type Trace struct {
	App, OrderID, RunID, PlanHash string
	Definition                    c.Ref
	Nodes                         []NodeTrace
}

type NodeTrace struct {
	ID         string
	Capability c.Ref
	Phase      w.Phase
	Attempts   []ExecutionTrace
}

type ExecutionTrace struct {
	ID          string
	Observation e.Observation
	Controls    e.Features
}

func (s Scheduler) visible(ctx context.Context, u user.User, orders Orders, app, order, run string) (w.Plan, w.Run, error) {
	if orders == nil {
		return w.Plan{}, w.Run{}, w.ErrBlocked
	}
	detail, err := orders.Detail(ctx, u, app, order)
	if err != nil {
		return w.Plan{}, w.Run{}, err
	}
	o := detail.Order
	if o.ID != order || o.Request.Target.App != app {
		return w.Plan{}, w.Run{}, w.ErrNotFound
	}
	p, r, err := s.Store.LoadRun(ctx, app, run)
	if err != nil {
		return w.Plan{}, w.Run{}, err
	}
	if r.Start.OrderID != o.ID || r.Start.ActorID != o.Owner {
		return w.Plan{}, w.Run{}, w.ErrNotFound
	}
	for _, step := range p.Steps() {
		if err = s.Center.AuthorizeBound(ctx, u, ac.View, p.Binding(step.ID)); err != nil {
			return w.Plan{}, w.Run{}, err
		}
	}
	return p, r, nil
}

// Trace is read-only. No refresh, queue claim, credential or input values.
func (s Scheduler) Trace(ctx context.Context, u user.User, orders Orders, app, order, run string) (Trace, error) {
	p, r, err := s.visible(ctx, u, orders, app, order, run)
	if err != nil {
		return Trace{}, err
	}
	out := Trace{App: app, OrderID: order, RunID: run, PlanHash: r.PlanHash, Definition: r.Definition}
	for _, step := range p.Steps() {
		n := r.Nodes[step.ID]
		node := NodeTrace{ID: step.ID, Capability: step.Capability, Phase: n.Phase}
		for _, a := range n.Attempts {
			controls := s.controls(ctx, u, p.Binding(step.ID), a, n.Phase, r.CancelRequested)
			node.Attempts = append(node.Attempts, ExecutionTrace{a.ID, a.Observation, controls})
		}
		out.Nodes = append(out.Nodes, node)
	}
	return out, nil
}
