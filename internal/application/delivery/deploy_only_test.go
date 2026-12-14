package delivery

import (
	"errors"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"testing"
)

func (sim *simulation) create(t *testing.T, req d.Request) d.Order {
	t.Helper()
	o, err := sim.Service.Create(t.Context(), operator, req)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func (sim *simulation) deployOnly(t *testing.T) d.Order {
	t.Helper()
	built := sim.built(t, sim.buildOnly())
	results, err := sim.Service.outputs(t.Context(), operator, built)
	if err != nil {
		t.Fatal(err)
	}
	return sim.create(t, d.Request{Key: "deploy", Mode: d.DeployOnly, Target: sim.target, Config: sim.rules.Config, Selections: []d.Selection{{Input: "server", OriginID: results["image"].ID}}})
}
func (sim *simulation) execute(t *testing.T, o d.Order) d.Order {
	t.Helper()
	out, err := sim.Service.Execute(t.Context(), operator, "shop", o.ID)
	if err != nil || out.State != d.Succeeded {
		t.Fatal(out.State, err)
	}
	return out
}
func TestDeployOnlyA2(t *testing.T) {
	sim := setup(t)
	o := sim.deployOnly(t)
	ctx := t.Context()
	if sim.deploys.Load() != 0 || sim.builds.Load() != 1 {
		t.Fatal("unexpected calls")
	}
	if _, err := sim.Service.Build(ctx, operator, "shop", o.ID); err == nil {
		t.Fatal("accepted build")
	}
	sim.deny = Build
	o = sim.approve(t, sim.prepare(t, o))
	sim.deny = Deploy
	if _, err := sim.Service.Execute(ctx, operator, "shop", o.ID); !errors.Is(err, ErrDenied) || sim.deploys.Load() != 0 {
		t.Fatal(err)
	}
	sim.deny = Build
	done := sim.execute(t, o)
	if done.Attempt != "" || done.Snapshot.Pins[0].Source.Kind != artifact.CI || sim.builds.Load() != 1 || sim.deploys.Load() != 1 {
		t.Fatal(done)
	}
}
func TestDeployUnknown(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	o := sim.approve(t, sim.prepare(t, sim.deployOnly(t)))
	sim.loseDeploy = true
	if o, err := sim.Service.Execute(ctx, operator, "shop", o.ID); !errors.Is(err, ErrUnknown) || o.State != d.Unknown {
		t.Fatal(o.State, err)
	}
	if _, err := sim.Service.Execute(ctx, operator, "shop", o.ID); err == nil || sim.deploys.Load() != 1 {
		t.Fatal(err)
	}
}
