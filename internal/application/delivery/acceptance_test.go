package delivery

import (
	"errors"
	"slices"
	"testing"

	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

// One producer, two independent consumers and a promotion. This deliberately
// excludes the v1 release manager and its schedulers and notification hooks.
func TestDeliveryAcceptance(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	sim.multi()
	req := sim.buildOnly()
	req.Outputs = []string{"image", "jar"}
	built := sim.built(t, req)
	if sim.deploys.Load() != 0 {
		t.Fatal("unexpected deployment")
	}
	original, err := s.Detail(ctx, operator, "shop", built.ID)
	if err != nil || len(original.Outputs) != 2 {
		t.Fatal(err)
	}
	img, jar := original.Outputs["image"], original.Outputs["jar"]
	replay := artifact.Registration{ApplicationID: "shop", Source: img.Source, RequestKey: built.Attempt, Outputs: []artifact.Output{jar.Output, img.Output}}
	got, err := sim.catalog.Register(ctx, user.User{ID: "bot", Status: user.StatusActive}, replay)
	if err != nil || len(got.Results) != 2 || got.Results[0].OriginID != img.ID || got.Results[1].OriginID != jar.ID {
		t.Fatal(err, got)
	}
	stage := sim.rules
	sim.rules.Target.Environment = "test"
	sim.rules.Config = "test-1"
	sim.rules.Inputs = stage.Inputs[1:]
	release := func(key, name, origin string) d.Order {
		req := d.Request{Key: key, Target: sim.rules.Target, Mode: d.DeployOnly, Config: sim.rules.Config, Selections: []d.Selection{{Input: name, OriginID: origin}}}
		return sim.execute(t, sim.approve(t, sim.prepare(t, sim.create(t, req))))
	}
	file := release("test", "package", jar.ID)
	if file.Snapshot.Pins[0].Kind != artifact.File {
		t.Fatal(file)
	}
	sim.rules = stage
	sim.rules.Inputs = stage.Inputs[:1]
	image := release("stage", "server", img.ID)
	sim.rules.Target.Environment = "prod"
	sim.rules.Config = "prod-1"
	promote := d.Request{Key: "prod", Mode: d.Promote, FromOrder: image.ID, Target: sim.rules.Target, Config: "prod-1"}
	prod := sim.execute(t, sim.approve(t, sim.prepare(t, sim.create(t, promote))))
	if !slices.Equal(prod.Snapshot.Pins, image.Snapshot.Pins) || prod.Snapshot.Pins[0].OriginID != img.ID || sim.builds.Load() != 1 || sim.deploys.Load() != 3 {
		t.Fatal(prod)
	}
}

func TestReplacedSelectionRequiresNewApproval(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	pending := sim.approve(t, sim.prepare(t, sim.deployOnly(t)))
	if err := sim.register(ctx, operator, artifact.Source{Kind: artifact.External, ID: "another"}, sim.produced); err != nil {
		t.Fatal(err)
	}
	external, err := sim.repo.FindOutput(ctx, artifact.OriginKey{ApplicationID: "shop", SourceKind: artifact.External, SourceID: "another", Name: "image"})
	if err != nil {
		t.Fatal(err)
	}
	req := pending.Request
	req.Selections[0].OriginID = external.ID
	if _, err := s.Create(ctx, operator, req); !errors.Is(err, d.ErrConflict) {
		t.Fatal(err)
	}
	req.Key = "new"
	next := sim.prepare(t, sim.create(t, req))
	if _, err := s.Approve(ctx, reviewer, "shop", next.ID, pending.Fingerprint); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, operator, "shop", next.ID); err == nil || sim.deploys.Load() != 0 {
		t.Fatal("approval transferred")
	}
	sim.execute(t, sim.approve(t, next))
}
