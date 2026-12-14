package workflow

import (
	"context"
	"time"

	ax "gos/internal/application/execution"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

type Store interface {
	LoadRun(context.Context, string, string) (w.Plan, w.Run, error)
	Update(context.Context, string, string, int64, func(w.Plan, *w.Run) error) (w.Run, error)
}

type Runtime struct {
	Store  Store
	Worker string
	Clock  func() time.Time
}

func (rt Runtime) now() int64 {
	if rt.Clock != nil {
		return rt.Clock().Unix()
	}
	return time.Now().Unix()
}

type claim struct {
	app, run, node, attempt string
	lease                   w.Lease
}

// Write back against the latest run only if the attempt, lease and cursor
// still match. Never retry external calls on an optimistic write conflict.
func (rt Runtime) save(ctx context.Context, c claim, apply func(w.Plan, *w.Run) error) (w.Run, error) {
	for range 4 {
		_, r, err := rt.Store.LoadRun(ctx, c.app, c.run)
		if err != nil {
			return w.Run{}, err
		}
		next, err := rt.Store.Update(ctx, c.app, c.run, r.Version, func(p w.Plan, current *w.Run) error {
			a := current.Nodes[c.node].Current()
			if !a.OwnedBy(c.lease, rt.now()) || a.ID != c.attempt || rt.Worker != c.lease.Worker {
				return w.ErrBlocked
			}
			return apply(p, current)
		})
		if err != w.ErrConflict {
			return next, err
		}
	}
	return w.Run{}, w.ErrConflict
}

// Reconcile has no Submit path. Missing references and unsupported native
// queries leave the resource protected for manual review.
func (rt Runtime) Reconcile(ctx context.Context, u user.User, app, run, id string, session ax.Session) (w.Run, error) {
	p, r, err := rt.Store.LoadRun(ctx, app, run)
	if err != nil {
		return w.Run{}, err
	}
	if u.ID != r.Start.ActorID || r.Nodes[id] == nil || !r.Nodes[id].Phase.InFlight() {
		return w.Run{}, w.ErrBlocked
	}
	r, err = rt.Store.Update(ctx, app, run, r.Version, func(p w.Plan, r *w.Run) error {
		_, err := p.Acquire(r, id, rt.Worker, rt.now(), 30)
		return err
	})
	if err != nil {
		return w.Run{}, err
	}
	a := r.Nodes[id].Current()
	c := claim{app, run, id, a.ID, a.Lease}
	ref := a.Observation.Ref
	session.Binding = p.Binding(id)
	session.Attempt = a.ID
	var result e.Observation
	if ref.ID == "" {
		err = e.ErrReference
	} else {
		result, err = session.Reconcile(ctx, u, ref)
		if err == e.ErrUnsupported {
			result, err = session.Observe(ctx, u, ref)
		}
	}
	updated, saveErr := rt.save(ctx, c, func(p w.Plan, r *w.Run) error {
		n := r.Nodes[id]
		if !n.Phase.InFlight() || n.Current().Observation.Ref != ref {
			return w.ErrBlocked
		}
		if err != nil {
			n.Phase = w.Review
			return nil
		}
		return p.Observe(r, id, ref, result, w.Inputs{})
	})
	if saveErr != nil {
		return w.Run{}, saveErr
	}
	return updated, err
}
