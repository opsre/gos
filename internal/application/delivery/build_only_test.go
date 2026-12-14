package delivery

import (
	"errors"
	d "gos/internal/domain/delivery"
	"testing"
)

func (sim *simulation) buildOnly() d.Request {
	req := sim.full()
	req.Mode = d.BuildOnly
	req.Config = ""
	req.Selections = nil
	return req
}
func TestBuildOnly(t *testing.T) {
	for _, check := range []bool{true, false} {
		sim := setup(t)
		sim.deny = Deploy
		req := sim.buildOnly()
		if check {
			sim.produced = nil
			req.Outputs = nil
		}
		o := sim.built(t, req)
		if o.State != d.Succeeded || o.Deployment != "" || sim.builds.Load() != 1 || sim.deploys.Load() != 0 {
			t.Fatal(o.State)
		}
		if _, err := sim.Service.Prepare(t.Context(), operator, "shop", o.ID); err == nil {
			t.Fatal("build only prepared CD")
		}
	}
}
func TestBuildOnlyUnknown(t *testing.T) {
	sim := setup(t)
	sim.loseBuild = true
	s := sim.Service
	ctx := t.Context()
	o, err := s.Create(ctx, operator, sim.buildOnly())
	if err != nil {
		t.Fatal(err)
	}
	if o, err := s.Build(ctx, operator, "shop", o.ID); !errors.Is(err, ErrUnknown) || o.State != d.Unknown {
		t.Fatal(o.State, err)
	}
	if _, err = s.Build(ctx, operator, "shop", o.ID); err == nil || sim.builds.Load() != 1 || sim.deploys.Load() != 0 {
		t.Fatal(err)
	}
}
