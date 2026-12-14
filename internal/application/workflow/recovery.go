package workflow

import (
	"context"
	"time"

	ac "gos/internal/application/capability"
	ax "gos/internal/application/execution"
	cap "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

// Results resolves typed outputs from verified platform evidence, not a
// provider's success flag. It may return an error pending late registration.
type Results interface {
	Resolve(context.Context, user.User, cap.Binding, e.Observation) (w.Inputs, error)
}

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
func (s Scheduler) Reconcile(ctx context.Context, u user.User, app, run, id string) (w.Run, error) {
	rt := s.Runtime
	p, r, err := rt.Store.LoadRun(ctx, app, run)
	if err != nil {
		return w.Run{}, err
	}
	if u.ID != r.Start.ActorID || r.Nodes[id] == nil || !r.Nodes[id].Phase.InFlight() {
		return w.Run{}, w.ErrBlocked
	}
	if err = s.Center.AuthorizeBound(ctx, u, ac.Use, p.Binding(id)); err != nil {
		return w.Run{}, err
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
	session := ax.Session{Center: s.Center, Registry: s.Registry, Binding: p.Binding(id), Attempt: a.ID}
	var result e.Observation
	if ref.ID == "" {
		err = e.ErrReference
	} else {
		result, err = session.Reconcile(ctx, u, ref)
		if err == e.ErrUnsupported {
			result, err = session.Observe(ctx, u, ref)
		}
	}
	var out w.Inputs
	if err == nil && result.State == e.Succeeded {
		schema := session.Binding.Definition.Outputs
		if _, mergeErr := e.Merge(a.Observation, ref, result); mergeErr != nil {
			err = mergeErr
		} else if len(schema.Fields)+len(schema.Artifacts) > 0 {
			if s.Results == nil {
				err = w.ErrBlocked
			} else {
				out, err = s.Results.Resolve(ctx, u, session.Binding, result)
			}
			if err == nil {
				err = schema.ValidateValues(out.Values, out.Pins)
			}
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
		return p.Observe(r, id, ref, result, out)
	})
	if saveErr != nil {
		return w.Run{}, saveErr
	}
	return updated, err
}
