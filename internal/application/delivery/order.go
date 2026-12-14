package delivery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

var ErrUnknown = errors.New("submission outcome unknown; reconcile before proceeding")

type BuildRequest struct {
	App      string
	Attempt  string
	Revision string
	Outputs  []string
}

// A producer registers through the authorized P1 port. These ports are
// driven explicitly in P2 tests only. They never poll or retry by themselves.
type Builder interface {
	Build(context.Context, BuildRequest) (BuildResult, error)
}
type Executor interface {
	Deploy(ctx context.Context, deploymentID string, snapshot d.Snapshot) (d.State, error)
}

type Service struct {
	Gate     Gate
	Store    d.Store
	Builder  Builder
	Executor Executor
}

func newID(prefix string) string {
	var b [16]byte
	rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func (s Service) Create(ctx context.Context, u user.User, req d.Request) (d.Order, error) {
	if s.Store == nil || !d.ValidID(req.Key) {
		return d.Order{}, d.ErrInvalid
	}
	if err := s.Gate.authorize(ctx, u, Create, req.Target); err != nil {
		return d.Order{}, err
	}
	// Replays can return an existing order with a complete input snapshot.
	if err := s.Gate.authorize(ctx, u, View, req.Target); err != nil {
		return d.Order{}, err
	}
	if req.Mode != d.Promote && req.Mode != d.Rollback && req.FromOrder != "" {
		return d.Order{}, d.ErrInvalid
	}
	switch req.Mode {
	case d.Promote, d.Rollback:
		if req.Revision != "" || len(req.Outputs) != 0 || len(req.Selections) != 0 {
			return d.Order{}, d.ErrInvalid
		}
		prior, err := s.prior(ctx, u, req)
		if err != nil {
			return d.Order{}, err
		}
		req.Outputs = nil
		req.Selections = selections(prior.Snapshot.Pins)
		return s.planDeployment(ctx, u, req)
	case d.DeployOnly:
		if req.Revision != "" || len(req.Outputs) != 0 {
			return d.Order{}, d.ErrInvalid
		}
		req.Outputs = nil
		return s.planDeployment(ctx, u, req)
	case d.Full, d.BuildOnly:
	default:
		return d.Order{}, d.ErrInvalid
	}
	if !d.ValidID(req.Revision) || len(req.Outputs) > 100 {
		return d.Order{}, d.ErrInvalid
	}
	if err := s.Gate.authorize(ctx, u, Build, req.Target); err != nil {
		return d.Order{}, err
	}
	req.Outputs = slices.Sorted(slices.Values(req.Outputs))
	for i, name := range req.Outputs {
		if !d.ValidID(name) || i > 0 && req.Outputs[i-1] == name {
			return d.Order{}, d.ErrInvalid
		}
	}
	if req.Mode == d.BuildOnly {
		if len(req.Selections) != 0 || req.Config != "" {
			return d.Order{}, d.ErrInvalid
		}
		req.Selections = nil
		return s.create(ctx, u, req)
	}
	if len(req.Outputs) == 0 {
		return d.Order{}, d.ErrInvalid
	}
	return s.planDeployment(ctx, u, req)
}

func (s Service) planDeployment(ctx context.Context, u user.User, req d.Request) (d.Order, error) {
	if err := s.Gate.authorize(ctx, u, Deploy, req.Target); err != nil {
		return d.Order{}, err
	}
	rules, err := s.Gate.rules(ctx, req.Target)
	if err != nil {
		return d.Order{}, err
	}
	if req.Config != rules.Config {
		return d.Order{}, ErrChanged
	}
	req.Selections, err = d.MapInputs(rules.Inputs, req.Selections, req.Outputs)
	if err != nil {
		return d.Order{}, err
	}
	return s.create(ctx, u, req)
}

func (s Service) create(ctx context.Context, u user.User, req d.Request) (d.Order, error) {
	now := time.Now().UTC()
	return s.Store.Create(ctx, d.Order{ID: newID("order"), Version: 1, Owner: u.ID, Request: req, State: d.Created, CreatedAt: now, UpdatedAt: now})
}

func (s Service) load(ctx context.Context, u user.User, app, id string, a Action) (d.Order, error) {
	if s.Store == nil || !d.ValidID(app) || !d.ValidID(id) {
		return d.Order{}, d.ErrInvalid
	}
	o, err := s.Store.Get(ctx, app, id)
	if err != nil {
		return d.Order{}, err
	}
	if o.Request.Target.App != app || o.ID != id {
		return d.Order{}, ErrDenied
	}
	if err := s.Gate.authorize(ctx, u, a, o.Request.Target); err != nil {
		return d.Order{}, err
	}
	return o, nil
}

func (s Service) save(ctx context.Context, o d.Order, state d.State) (d.Order, error) {
	o.State = state
	o.UpdatedAt = time.Now().UTC()
	return s.Store.Save(ctx, o)
}
