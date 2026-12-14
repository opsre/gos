package workflow

import (
	"context"
	ac "gos/internal/application/capability"
	ax "gos/internal/application/execution"
	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

func (s Scheduler) controls(ctx context.Context, u user.User, b c.Binding, a w.Attempt, phase w.Phase, cancelled bool) e.Features {
	if s.Registry == nil || !a.Observation.Ref.Matches(e.Request{Binding: b, Attempt: a.ID}) || s.Center.AuthorizeBound(ctx, u, ac.Use, b) != nil {
		return e.Features{}
	}
	x, err := s.Registry.Resolve(b.Instance)
	if err != nil {
		return e.Features{}
	}
	f := x.Features()
	_, logs := x.(e.Logger)
	_, cancel := x.(e.Canceller)
	_, reconcile := x.(e.Reconciler)
	active := phase.InFlight() && !a.Observation.State.Terminal()
	return e.Features{Logs: f.Logs && logs, Observe: f.Observe && active, Cancel: active && !cancelled && f.Cancel && cancel, Reconcile: active && f.Reconcile && reconcile}
}

func (s Scheduler) Logs(ctx context.Context, u user.User, orders Orders, app, order, run, id, attempt string, cursor e.Cursor) (e.Page, error) {
	p, r, err := s.visible(ctx, u, orders, app, order, run)
	if err != nil {
		return e.Page{}, err
	}
	n := r.Nodes[id]
	if n == nil {
		return e.Page{}, w.ErrNotFound
	}
	for _, a := range n.Attempts {
		if a.ID != attempt {
			continue
		}
		ref := a.Observation.Ref
		if ref.ID == "" || cursor != (e.Cursor{}) && cursor.Ref != ref {
			return e.Page{}, e.ErrReference
		}
		session := ax.Session{Center: s.Center, Registry: s.Registry, Attempt: attempt, Binding: p.Binding(id)}
		return session.Logs(ctx, u, ref, cursor)
	}
	return e.Page{}, w.ErrNotFound
}
