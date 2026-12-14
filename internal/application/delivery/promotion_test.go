package delivery

import (
	"errors"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"slices"
	"testing"
)

func TestPromoteA3(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	stage := sim.execute(t, sim.approve(t, sim.prepare(t, sim.deployOnly(t))))
	// The registry now advertises the same tag for different bytes.
	moved := sim.produced[0]
	moved.SHA256 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if _, err := sim.repo.Register(ctx, artifact.Registration{ApplicationID: "shop", ActorID: "importer", Source: artifact.Source{Kind: artifact.External, ID: "new"}, RequestKey: "new", Outputs: []artifact.Output{moved}}); err != nil {
		t.Fatal(err)
	}
	prod := sim.target
	prod.Environment = "prod"
	sim.rules.Target = prod
	sim.rules.Config = "prod-2"
	req := d.Request{Mode: d.Promote, Key: "promote", Target: prod, FromOrder: stage.ID, Config: sim.rules.Config}
	p := sim.prepare(t, sim.create(t, req))
	if _, err := sim.Service.Approve(ctx, reviewer, "shop", p.ID, stage.Fingerprint); err == nil {
		t.Fatal("reused approval")
	}
	sim.approve(t, p)
	sim.data = ""
	if _, err := sim.Service.Execute(ctx, operator, "shop", p.ID); !errors.Is(err, ErrUnavailable) || sim.deploys.Load() != 1 {
		t.Fatal(err)
	}
	sim.data = "bytes"
	done := sim.execute(t, p)
	if !slices.Equal(done.Snapshot.Pins, stage.Snapshot.Pins) || done.Snapshot.Rules.Config != "prod-2" || done.Deployment == stage.Deployment || sim.builds.Load() != 1 {
		t.Fatal(done)
	}
}

func TestApprovalDrift(t *testing.T) {
	for _, change := range []func(*d.Rules){
		func(r *d.Rules) { r.Config = "new" },
		func(r *d.Rules) { r.ApprovalPolicy = "new" },
		func(r *d.Rules) { r.PermissionPolicy = "new" },
		func(r *d.Rules) { r.Capability = "new" },
		func(r *d.Rules) { r.Implementation = "new" },
	} {
		sim := setup(t)
		o := sim.approve(t, sim.prepare(t, sim.deployOnly(t)))
		old := sim.rules
		change(&sim.rules)
		got, err := sim.Service.Execute(t.Context(), operator, "shop", o.ID)
		if !errors.Is(err, ErrChanged) || got.State != d.Invalidated {
			t.Fatal(got.State, err)
		}
		sim.rules = old
		if _, err := sim.Service.Execute(t.Context(), operator, "shop", o.ID); err == nil || sim.deploys.Load() != 0 {
			t.Fatal(err)
		}
	}
}
