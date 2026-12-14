package delivery

import (
	"errors"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"testing"
)

func TestDeployRequiresSuccessfulProducer(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	bot := user.User{ID: "bot", Status: user.StatusActive}
	src := artifact.Source{Kind: artifact.CI, ID: "unconfirmed", Revision: "abc"}
	if err := sim.repo.BindArtifactAttempt(ctx, "shop", bot.ID, src); err != nil {
		t.Fatal(err)
	}
	if err := sim.register(ctx, bot, src, sim.produced); err != nil {
		t.Fatal(err)
	}
	origin, err := sim.repo.FindOutput(ctx, artifact.OriginKey{ApplicationID: "shop", SourceKind: artifact.CI, SourceID: src.ID, Name: "image"})
	if err != nil {
		t.Fatal(err)
	}
	req := d.Request{Key: "bypass", Mode: d.DeployOnly, Target: sim.target, Config: sim.rules.Config, Selections: []d.Selection{{Input: "server", OriginID: origin.ID}}}
	o := sim.create(t, req)
	if _, err := sim.Service.Prepare(ctx, operator, "shop", o.ID); !errors.Is(err, ErrBuild) || sim.deploys.Load() != 0 {
		t.Fatal(err)
	}
}

func TestExternalNoCI(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	if err := sim.register(ctx, operator, artifact.Source{Kind: artifact.External, ID: "import"}, sim.produced); err != nil {
		t.Fatal(err)
	}
	origin, err := sim.repo.FindOutput(ctx, artifact.OriginKey{ApplicationID: "shop", SourceKind: artifact.External, SourceID: "import", Name: "image"})
	if err != nil {
		t.Fatal(err)
	}
	req := d.Request{Key: "external", Mode: d.DeployOnly, Target: sim.target, Config: sim.rules.Config, Selections: []d.Selection{{Input: "server", OriginID: origin.ID}}}
	sim.execute(t, sim.approve(t, sim.prepare(t, sim.create(t, req))))
	if sim.builds.Load() != 0 || sim.deploys.Load() != 1 {
		t.Fatal("unexpected calls")
	}
}
