package delivery

import (
	"context"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"time"
)

func (s Service) decide(ctx context.Context, u user.User, o d.Order, state d.State) (d.Order, error) {
	o.Decisions = append(o.Decisions, d.Decision{Actor: u.ID, State: state, Fingerprint: o.Fingerprint, At: time.Now().UTC()})
	return s.save(ctx, o, state)
}

func (s Service) Reject(ctx context.Context, u user.User, app, id, fingerprint string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Approve)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Pending || o.Owner == u.ID || fingerprint == "" || o.Fingerprint != fingerprint || o.Snapshot.Fingerprint(id) != fingerprint {
		return d.Order{}, ErrChanged
	}
	return s.decide(ctx, u, o, d.Rejected)
}

// Revoking an approval competes with the submit claim on the same version.
func (s Service) Revoke(ctx context.Context, u user.User, app, id, fingerprint string) (d.Order, error) {
	o, err := s.load(ctx, u, app, id, Approve)
	if err != nil {
		return d.Order{}, err
	}
	if o.State != d.Approved || o.Approver != u.ID || fingerprint == "" || o.Fingerprint != fingerprint {
		return d.Order{}, ErrChanged
	}
	return s.decide(ctx, u, o, d.Revoked)
}
