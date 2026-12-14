package delivery

import (
	"context"
	"errors"
	"slices"

	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

func (s Service) Build(ctx context.Context, u user.User, app, id string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Build)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Created || (o.Request.Mode != d.Full && o.Request.Mode != d.BuildOnly) || s.Builder == nil || u.ID != o.Owner {
		return d.Order{}, d.ErrConflict
	}
	o.Attempt = newID("attempt")
	o, err = s.save(ctx, o, d.Building)
	if err != nil {
		return d.Order{}, err
	}
	r, err := s.Builder.Build(ctx, BuildRequest{App: app, Attempt: o.Attempt, Revision: o.Request.Revision, Outputs: slices.Clone(o.Request.Outputs)})
	if err != nil || r.ApplicationID != app || r.AttemptID != o.Attempt || r.Revision != o.Request.Revision {
		return s.unknown(ctx, o)
	}
	if !r.Succeeded {
		return s.save(ctx, o, d.Failed)
	}
	o, err = s.save(ctx, o, d.Built)
	if err != nil || o.Request.Mode != d.BuildOnly {
		return o, err
	}
	return s.FinishBuild(ctx, u, app, id)
}

// FinishBuild can be repeated while waiting for a late registration. It never
// invokes the producer a second time or starts a deployment.
func (s Service) FinishBuild(ctx context.Context, u user.User, app, id string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Build)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Built || o.Request.Mode != d.BuildOnly || u.ID != o.Owner {
		return d.Order{}, d.ErrConflict
	}
	if _, err = s.outputs(ctx, u, o); err != nil {
		return o, err
	}
	return s.save(ctx, o, d.Succeeded)
}

func (s Service) unknown(ctx context.Context, o d.Order) (d.Order, error) {
	saved, err := s.save(ctx, o, d.Unknown)
	if err != nil {
		return d.Order{}, err
	}
	return saved, ErrUnknown
}

func (s Service) Prepare(ctx context.Context, u user.User, app, id string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Deploy)
	if err != nil {
		return d.Order{}, err
	}
	if o.Owner != u.ID {
		return d.Order{}, d.ErrConflict
	}
	req := o.Request
	selected := req.Selections
	switch {
	case req.Mode == d.Full && o.State == d.Built:
		results, err := s.outputs(ctx, u, o)
		if err != nil {
			return d.Order{}, err
		}
		selected, err = d.SelectOrigins(req.Selections, results)
		if err != nil {
			return d.Order{}, err
		}
	case req.Mode == d.DeployOnly && o.State == d.Created:
	case (req.Mode == d.Promote || req.Mode == d.Rollback) && o.State == d.Created:
	default:
		return d.Order{}, d.ErrConflict
	}
	o.Snapshot, err = s.Gate.freeze(ctx, u, req.Target, req.Config, selected)
	if err != nil {
		return d.Order{}, err
	}
	if err := s.checkSources(ctx, u, o); err != nil {
		return d.Order{}, err
	}
	o.Deployment = newID("deployment")
	o.Fingerprint = o.Snapshot.Fingerprint(o.ID)
	return s.save(ctx, o, d.Pending)
}

func (s Service) checkSources(ctx context.Context, u user.User, o d.Order) error {
	for _, pin := range o.Snapshot.Pins {
		if pin.Source.Kind == artifact.External {
			continue
		}
		ok, err := s.Store.Produced(ctx, o.Request.Target.App, pin)
		if err != nil {
			return err
		}
		if !ok {
			return ErrBuild
		}
	}
	return s.checkPrior(ctx, u, o)
}

func (s Service) Approve(ctx context.Context, u user.User, app, id, fingerprint string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Approve)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Pending || o.Owner == u.ID || fingerprint == "" || fingerprint != o.Fingerprint || o.Snapshot.Fingerprint(id) != fingerprint {
		return d.Order{}, ErrChanged
	}
	rules, err := s.Gate.rules(ctx, o.Request.Target)
	if err != nil {
		return d.Order{}, err
	}
	current := o.Snapshot
	current.Rules = rules
	if current.Fingerprint(id) != fingerprint {
		return s.invalidate(ctx, o)
	}
	o.Approver = u.ID
	return s.decide(ctx, u, o, d.Approved)
}

func selections(pins []d.Pin) []d.Selection {
	picks := make([]d.Selection, len(pins))
	for j, p := range pins {
		picks[j] = d.Selection{Input: p.Input, OriginID: p.OriginID}
	}
	return picks
}

func (s Service) Execute(ctx context.Context, u user.User, app, id string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Deploy)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Approved || o.Owner != u.ID || o.Approver == "" || o.Approver == u.ID || s.Executor == nil {
		return d.Order{}, d.ErrConflict
	}
	rules, err := s.Gate.rules(ctx, o.Request.Target)
	if err != nil {
		return d.Order{}, err
	}
	expected := o.Snapshot
	expected.Rules = rules
	if expected.Fingerprint(id) != o.Fingerprint {
		return s.invalidate(ctx, o)
	}
	snap, err := s.Gate.freeze(ctx, u, o.Request.Target, o.Request.Config, selections(o.Snapshot.Pins))
	if errors.Is(err, ErrChanged) || errors.Is(err, d.ErrIncompatible) {
		return s.invalidate(ctx, o)
	}
	if err != nil {
		return d.Order{}, err
	}
	if o.Fingerprint == "" || o.Snapshot.Fingerprint(id) != o.Fingerprint || snap.Fingerprint(id) != o.Fingerprint {
		return s.invalidate(ctx, o)
	}
	if err := s.checkSources(ctx, u, o); err != nil {
		return d.Order{}, err
	}
	o, err = s.save(ctx, o, d.Submitting)
	if err != nil {
		return d.Order{}, err
	}
	state, err := s.Executor.Deploy(ctx, o.Deployment, snap)
	if err != nil || state != d.Succeeded && state != d.Failed {
		return s.unknown(ctx, o)
	}
	return s.save(ctx, o, state)
}
