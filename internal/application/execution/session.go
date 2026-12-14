package execution

import (
	"context"

	ac "gos/internal/application/capability"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
)

// Session is an internal, one-attempt handle. It does not decide when to
// submit. The caller owns the persisted claim and approval checks.
type Session struct {
	Center   ac.Center
	Registry *Registry
	Binding  c.Binding
	Attempt  string
}

func (s Session) resolve(ctx context.Context, u user.User, ref *e.Reference) (e.Executor, error) {
	if s.Registry == nil || !d.ValidID(s.Attempt) {
		return nil, e.ErrUnavailable
	}
	if ref == nil {
		if err := s.Center.Recheck(ctx, u, s.Binding); err != nil {
			return nil, err
		}
	} else {
		if !ref.Matches(e.Request{Attempt: s.Attempt, Binding: s.Binding}) {
			return nil, e.ErrReference
		}
		if err := s.Center.AuthorizeBound(ctx, u, ac.Use, s.Binding); err != nil {
			return nil, err
		}
	}
	return s.Registry.Resolve(s.Binding.Instance)
}

func (s Session) Submit(ctx context.Context, u user.User, values map[string]string, pins []d.Pin) (e.Submission, error) {
	rejected := e.Submission{Outcome: e.Rejected}
	x, err := s.resolve(ctx, u, nil)
	if err != nil {
		return rejected, err
	}
	args, err := s.Binding.Definition.Inputs.Map(s.Binding.Mapping, values, pins)
	if err != nil {
		return rejected, err
	}
	r := e.Request{Attempt: s.Attempt, Binding: s.Binding.Clone(), Args: args}
	return x.Submit(ctx, r).Normalize(r), nil
}

func (s Session) Observe(ctx context.Context, u user.User, ref e.Reference) (e.Observation, error) {
	x, err := s.resolve(ctx, u, &ref)
	if err != nil {
		return e.Observation{}, err
	}
	if !x.Features().Observe {
		return e.Observation{}, e.ErrUnsupported
	}
	return x.Observe(ctx, ref)
}
func (s Session) Cancel(ctx context.Context, u user.User, ref e.Reference) error {
	x, err := s.resolve(ctx, u, &ref)
	if err != nil {
		return err
	}
	api, ok := x.(e.Canceller)
	if !ok || !x.Features().Cancel {
		return e.ErrUnsupported
	}
	return api.Cancel(ctx, ref)
}
func (s Session) Reconcile(ctx context.Context, u user.User, ref e.Reference) (e.Observation, error) {
	x, err := s.resolve(ctx, u, &ref)
	if err != nil {
		return e.Observation{}, err
	}
	api, ok := x.(e.Reconciler)
	if !ok || !x.Features().Reconcile {
		return e.Observation{}, e.ErrUnsupported
	}
	return api.Reconcile(ctx, ref)
}
func (s Session) Logs(ctx context.Context, u user.User, ref e.Reference, cursor e.Cursor) (e.Page, error) {
	x, err := s.resolve(ctx, u, &ref)
	if err != nil {
		return e.Page{}, err
	}
	api, ok := x.(e.Logger)
	if !ok || !x.Features().Logs {
		return e.Page{}, e.ErrUnsupported
	}
	return api.Logs(ctx, ref, cursor)
}
