package delivery

import (
	"context"

	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

func (s Service) Environment(ctx context.Context, u user.User, t d.Target) (d.Environment, error) {
	if err := s.Gate.authorize(ctx, u, View, t); err != nil {
		return d.Environment{}, err
	}
	if s.Store == nil {
		return d.Environment{}, d.ErrInvalid
	}
	return s.Store.Environment(ctx, t)
}

func (s Service) History(ctx context.Context, u user.User, t d.Target, before int64, limit int) ([]d.Deployment, error) {
	if err := s.Gate.authorize(ctx, u, View, t); err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, d.ErrInvalid
	}
	return s.Store.History(ctx, t, before, limit)
}
