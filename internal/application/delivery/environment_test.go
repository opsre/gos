package delivery

import (
	"errors"
	d "gos/internal/domain/delivery"
	"testing"
)

func TestEnvironment(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	first := sim.execute(t, sim.approve(t, sim.prepare(t, sim.deployOnly(t))))
	next := first.Request
	launch := func(key string) (d.Order, error) {
		next.Key = key
		approved := sim.approve(t, sim.prepare(t, sim.create(t, next)))
		return s.Execute(ctx, operator, "shop", approved.ID)
	}
	sim.failDeploy = true
	second, err := launch("second")
	if err != nil || second.State != d.Failed {
		t.Fatal(err)
	}
	env, err := s.Environment(ctx, operator, sim.target)
	if err != nil || env.LastSuccess.Order.ID != first.ID || env.Desired.Order.ID != second.ID || env.Desired.Order.State != d.Failed {
		t.Fatal(env, err)
	}
	sim.loseDeploy = true
	unknown, err := launch("unknown")
	if !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
	if _, err := launch("after-unknown"); !errors.Is(err, d.ErrConflict) || sim.deploys.Load() != 3 {
		t.Fatal(err)
	}
	env, err = s.Environment(ctx, operator, sim.target)
	if err != nil || env.LastSuccess.Generation != 1 || env.Desired.Generation != 3 || env.Desired.Order.ID != unknown.ID {
		t.Fatal(env, err)
	}
	items, err := s.History(ctx, operator, sim.target, 3, 1)
	if err != nil || len(items) != 1 || items[0].Order.ID != second.ID {
		t.Fatal(items, err)
	}
	other := sim.target
	other.Resource = "worker"
	env, err = s.Environment(ctx, operator, other)
	if err != nil || env.Desired.Generation != 0 {
		t.Fatal(env, err)
	}
	sim.deny = View
	if _, err := s.History(ctx, operator, sim.target, 0, 10); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
}
