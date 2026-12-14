package delivery

import (
	"context"
	"slices"

	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

func (s Service) Build(ctx context.Context, u user.User, app, id string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Build)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Created || o.Request.Mode != d.Full || s.Builder == nil || u.ID != o.Owner {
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
	return s.save(ctx, o, d.Built)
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
	if o.State != d.Built || o.Owner != u.ID {
		return d.Order{}, d.ErrConflict
	}
	req := o.Request
	result := BuildResult{ApplicationID: app, AttemptID: o.Attempt, Revision: req.Revision, Succeeded: true}
	results, err := ResolveBuild(ctx, s.Gate.Catalog, u, app, o.Attempt, req.Revision, req.Outputs, result)
	if err != nil {
		return d.Order{}, err
	}
	selected, err := d.SelectOrigins(req.Selections, results)
	if err != nil {
		return d.Order{}, err
	}
	o.Snapshot, err = s.Gate.freeze(ctx, u, req.Target, req.Config, selected)
	if err != nil {
		return d.Order{}, err
	}
	o.Deployment = newID("deployment")
	o.Fingerprint = o.Snapshot.Fingerprint(o.ID)
	return s.save(ctx, o, d.Pending)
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
		return d.Order{}, ErrChanged
	}
	o.Approver = u.ID
	return s.save(ctx, o, d.Approved)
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
	snap, err := s.Gate.freeze(ctx, u, o.Request.Target, o.Request.Config, selections(o.Snapshot.Pins))
	if err != nil {
		return d.Order{}, err
	}
	if o.Fingerprint == "" || o.Snapshot.Fingerprint(id) != o.Fingerprint || snap.Fingerprint(id) != o.Fingerprint {
		return d.Order{}, ErrChanged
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
