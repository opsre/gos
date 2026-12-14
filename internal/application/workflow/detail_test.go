package workflow

import (
	"context"
	ad "gos/internal/application/delivery"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"testing"
)

type orders struct{}

func (orders) Detail(_ context.Context, u user.User, app, id string) (ad.Detail, error) {
	if u.ID != "owner" || app != "app" {
		return ad.Detail{}, ad.ErrDenied
	}
	return ad.Detail{Order: d.Order{ID: id, Owner: u.ID, Request: d.Request{Target: d.Target{App: app}}}}, nil
}

func TestTrace(t *testing.T) {
	f := &fakePlatform{}
	s, u, _ := setup(t, f)
	ctx := t.Context()
	if _, err := s.Dispatch(ctx, u, "app", "run", "one"); err != nil {
		t.Fatal(err)
	}
	trace, err := s.Trace(ctx, u, orders{}, "app", "order", "run")
	if err != nil || trace.Nodes[0].Attempts[0].Observation.Ref.ID != "job" || f.queries.Load() != 0 {
		t.Fatal("missing link or external refresh", err)
	}
	if _, err = s.Trace(ctx, u, orders{}, "app", "other", "run"); err == nil {
		t.Fatal("wrong order")
	}
	if _, err = s.Trace(ctx, u, orders{}, "other", "order", "run"); err == nil {
		t.Fatal("wrong app")
	}
	u.ID = "stranger"
	if _, err = s.Trace(ctx, u, orders{}, "app", "order", "run"); err == nil {
		t.Fatal("access")
	}
	u.ID = "owner"
	s.Center.Policy = nil
	if _, err = s.Trace(ctx, u, orders{}, "app", "order", "run"); err == nil {
		t.Fatal("target permission")
	}
}
