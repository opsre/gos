package workflow

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
	"gos/internal/infrastructure/persistence/sqlrepo"
)

func (f *fileCatalog) Resolve(_ context.Context, _ user.User, b c.Binding, obs e.Observation) (w.Inputs, error) {
	if f.origin.Source.ID != obs.Ref.Attempt {
		return w.Inputs{}, w.ErrBlocked
	}
	pin, err := d.PinOrigin(b.Target.App, b.Definition.Outputs.Artifacts[0], f.origin)
	return w.Inputs{Pins: []d.Pin{pin}}, err
}

func TestBuildToDeployment(t *testing.T) {
	f := &fakePlatform{}
	s, u, clock := setup(t, f)
	ctx := t.Context()
	store := s.Store.(*sqlrepo.WorkflowStore)
	p, _, err := store.LoadRun(ctx, "app", "run")
	if err != nil {
		t.Fatal(err)
	}
	b := p.Binding("one")
	def := w.Definition{App: "app", Ref: c.Ref{Key: "chain", Version: "v1"}}
	for _, category := range []c.Category{c.Build, c.Deploy} {
		id := string(category)
		ref := c.Ref{Key: id, Version: "v1"}
		contract := c.Definition{Ref: ref, Title: id, Category: category}
		node := w.Node{ID: id, Target: b.Target, Capability: ref}
		var mapping []c.Mapping
		spec := d.Input{Name: "jar", Kind: artifact.File, Format: "jar"}
		if category == c.Build {
			contract.Outputs.Artifacts = []d.Input{spec}
		} else {
			spec.Name = "pkg"
			contract.Inputs.Artifacts = []d.Input{spec}
			node.Wires = []w.Wire{{From: "build", Output: "jar", Input: "pkg"}}
			mapping = []c.Mapping{{Key: "pkg", Native: "PKG"}}
		}
		if err = s.Center.Catalog.Publish(contract); err != nil {
			t.Fatal(err)
		}
		_, err = s.Center.Catalog.Bind(b.Target, c.Implementation{Ref: ref, Contract: ref, Adapter: "fake", Operation: id}, b.Instance, mapping)
		if err != nil {
			t.Fatal(err)
		}
		def.Nodes = append(def.Nodes, node)
	}
	v, err := Compile(ctx, s.Center, u, def)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Publish(ctx, v); err != nil {
		t.Fatal(err)
	}
	if _, err = store.CreateRun(ctx, v, "chain", w.Start{App: "app", OrderID: "chain", ActorID: u.ID, RequestKey: "chain"}); err != nil {
		t.Fatal(err)
	}
	r, err := s.Dispatch(ctx, u, "app", "chain", "build")
	if err != nil {
		t.Fatal(err)
	}
	key := r.Nodes["build"].Current().ID
	*clock += 31
	if _, err = s.Reconcile(ctx, u, "app", "chain", "build"); err == nil {
		t.Fatal("missing outputs")
	}
	if _, err = s.Dispatch(ctx, u, "app", "chain", "deploy"); err == nil {
		t.Fatal("premature deploy")
	}
	files := &fileCatalog{content: "jar", origin: artifact.Origin{ID: "origin", ApplicationID: "app", ActorID: "actor", ArtifactID: "blob", LocationID: "loc", Source: artifact.Source{Kind: artifact.CI, ID: key, Revision: "abc"}, Output: artifact.Output{Name: "jar", Kind: artifact.File, Format: "jar", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("jar"))), Location: artifact.Location{RepositoryID: "repo", Path: "dist/app.jar"}}}}
	s.Results = files
	s.Artifacts = Artifacts{files, files}
	*clock += 31
	if _, err = s.Reconcile(ctx, u, "app", "chain", "build"); err != nil {
		t.Fatal(err)
	}
	files.content = "changed"
	if _, err = s.Dispatch(ctx, u, "app", "chain", "deploy"); err == nil {
		t.Fatal("changed file")
	}
	files.content = "jar"
	r, err = s.Dispatch(ctx, u, "app", "chain", "deploy")
	if err != nil {
		t.Fatal(err)
	}
	pin := r.Nodes["deploy"].Current().Inputs.Pins[0]
	if pin.Source.ID != key || pin.Input != "pkg" || pin.SHA256 != files.origin.Output.SHA256 || f.submits.Load() != 2 {
		t.Fatal("wrong artifact or duplicate")
	}
	*clock += 31
	r, err = s.Reconcile(ctx, u, "app", "chain", "deploy")
	if err != nil || !r.Finished() || len(r.Notices) != 2 {
		t.Fatal("incomplete", err)
	}
}
