package delivery

import (
	"errors"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"sync"
	"testing"
)

func (sim *simulation) built(t *testing.T, req d.Request) d.Order {
	t.Helper()
	ctx := t.Context()
	o, err := sim.Service.Create(ctx, operator, req)
	if err != nil {
		t.Fatal(err)
	}
	o, err = sim.Service.Build(ctx, operator, "shop", o.ID)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func (sim *simulation) approve(t *testing.T, o d.Order) d.Order {
	t.Helper()
	a, err := sim.Service.Approve(t.Context(), reviewer, "shop", o.ID, o.Fingerprint)
	if err != nil || a.State != d.Approved {
		t.Fatal(err, a.State)
	}
	return a
}
func (sim *simulation) prepare(t *testing.T, o d.Order) d.Order {
	t.Helper()
	p, err := sim.Service.Prepare(t.Context(), operator, "shop", o.ID)
	if err != nil || p.State != d.Pending {
		t.Fatal(err, p.State)
	}
	return p
}
func TestFullRelease(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	o := sim.built(t, sim.full())
	if o.State != d.Built || sim.builds.Load() != 1 {
		t.Fatal(o.State)
	}
	p := sim.prepare(t, o)
	if len(p.Snapshot.Pins) != 1 || p.Snapshot.Pins[0].Source.ID != o.Attempt {
		t.Fatal(p)
	}
	if _, err := s.Execute(ctx, operator, "shop", o.ID); err == nil || sim.deploys.Load() != 0 {
		t.Fatal("unapproved")
	}
	if _, err := s.Approve(ctx, reviewer, "shop", o.ID, "wrong"); err == nil {
		t.Fatal("wrong approval")
	}
	sim.approve(t, p)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := s.Execute(ctx, operator, "shop", o.ID)
			if err != nil && !errors.Is(err, d.ErrConflict) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	end, err := s.Store.Get(ctx, "shop", o.ID)
	if err != nil || end.State != d.Succeeded || sim.deploys.Load() != 1 {
		t.Fatal(end.State, err, sim.deploys.Load())
	}
}
func TestNoDeploymentOnBuildFailure(t *testing.T) {
	for _, failure := range []bool{true, false} {
		sim := setup(t)
		sim.failBuild = failure
		sim.produced = nil
		o := sim.built(t, sim.full())
		if failure && o.State != d.Failed {
			t.Fatal(o.State)
		}
		_, err := sim.Service.Prepare(t.Context(), operator, "shop", o.ID)
		if err == nil || !failure && !errors.Is(err, artifact.ErrMissingOutput) || sim.deploys.Load() != 0 {
			t.Fatal(err)
		}
	}
}
