package delivery

import (
	"errors"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"testing"
)

func (sim *simulation) multi() d.Request {
	req := sim.full()
	file := artifact.Output{Name: "jar", Kind: artifact.File, Format: "jar", Location: artifact.Location{RepositoryID: "files", Path: "shop.jar", ObjectVersion: "v1"}, SHA256: sim.produced[0].SHA256}
	sim.produced = append(sim.produced, file)
	sim.rules.Inputs = append(sim.rules.Inputs, d.Input{Name: "package", Kind: artifact.File, Format: "jar"})
	req.Outputs = append(req.Outputs, "jar")
	req.Selections = append(req.Selections, d.Selection{Input: "package", Output: "jar"})
	return req
}
func TestMultiInputA6(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	req := sim.multi()
	missing := req
	missing.Selections = missing.Selections[:1]
	if _, err := s.Create(ctx, operator, missing); !errors.Is(err, artifact.ErrMissingOutput) {
		t.Fatal(err)
	}
	o := sim.approve(t, sim.prepare(t, sim.built(t, req)))
	pins := o.Snapshot.Pins
	if len(pins) != 2 || pins[0].Input != "package" || pins[0].Format != "jar" || pins[1].Kind != artifact.Image {
		t.Fatal(pins)
	}
	if err := sim.catalog.Disable(ctx, operator, "shop", pins[1].ArtifactID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Execute(ctx, operator, "shop", o.ID); err == nil || sim.deploys.Load() != 0 {
		t.Fatal(err)
	}
}
func TestBatchReady(t *testing.T) {
	sim := setup(t)
	o := sim.execute(t, sim.approve(t, sim.prepare(t, sim.built(t, sim.multi()))))
	var count int
	if err := sim.db.QueryRow("SELECT COUNT(*) FROM delivery_input WHERE deployment_id=?", o.Deployment).Scan(&count); err != nil || count != 2 || sim.deploys.Load() != 1 {
		t.Fatal(count, err)
	}
}
func TestExternalFileA5(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	sim.multi()
	file := sim.produced[1]
	if err := sim.register(ctx, operator, artifact.Source{Kind: artifact.External, ID: "upload"}, []artifact.Output{file}); err != nil {
		t.Fatal(err)
	}
	origin, err := sim.repo.FindOutput(ctx, artifact.OriginKey{ApplicationID: "shop", SourceKind: artifact.External, SourceID: "upload", Name: "jar"})
	if err != nil {
		t.Fatal(err)
	}
	sim.rules.Inputs = sim.rules.Inputs[:1]
	req := d.Request{Mode: d.DeployOnly, Key: "external", Config: sim.rules.Config, Target: sim.target, Selections: []d.Selection{{Input: "server", OriginID: origin.ID}}}
	if _, err := sim.Service.Prepare(ctx, operator, "shop", sim.create(t, req).ID); !errors.Is(err, d.ErrIncompatible) || sim.deploys.Load() != 0 || sim.builds.Load() != 0 {
		t.Fatal(err)
	}
}
