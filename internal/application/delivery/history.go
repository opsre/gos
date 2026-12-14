package delivery

import (
	"context"
	"slices"

	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

func (s Service) prior(ctx context.Context, u user.User, req d.Request) (d.Order, error) {
	o, err := s.load(ctx, u, req.Target.App, req.FromOrder, View)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Succeeded || o.Deployment == "" || len(o.Snapshot.Pins) == 0 || o.Fingerprint != o.Snapshot.Fingerprint(o.ID) {
		return d.Order{}, d.ErrInvalid
	}
	switch req.Mode {
	case d.Rollback:
		if o.Request.Target != req.Target {
			return d.Order{}, d.ErrInvalid
		}
	case d.Promote:
		if o.Request.Target.Environment == req.Target.Environment {
			return d.Order{}, d.ErrInvalid
		}
	default:
		return d.Order{}, d.ErrInvalid
	}
	return o, nil
}

func (s Service) checkPrior(ctx context.Context, u user.User, o d.Order) error {
	if o.Request.FromOrder == "" {
		return nil
	}
	prior, err := s.prior(ctx, u, o.Request)
	if err != nil {
		return err
	}
	if !slices.Equal(prior.Snapshot.Pins, o.Snapshot.Pins) {
		return ErrChanged
	}
	return nil
}

// A stale approval cannot be revived by rolling the policy back. The next
// request must use a new order ID, fingerprint and decision.
func (s Service) invalidate(ctx context.Context, o d.Order) (d.Order, error) {
	saved, err := s.save(ctx, o, d.Invalidated)
	if err != nil {
		return d.Order{}, err
	}
	return saved, ErrChanged
}
