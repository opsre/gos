package delivery

import (
	"context"
	"crypto/sha256"
	"fmt"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"io"
	"strings"
	"testing"
)

type fixture struct {
	outputs
	origins   map[string]artifact.Origin
	target    d.Target
	rules     d.Rules
	deny      Action
	untrusted bool
	data      string
}

var operator = user.User{ID: "operator", Status: user.StatusActive}
var reviewer = user.User{ID: "reviewer", Status: user.StatusActive}

func newFixture() *fixture {
	target := d.Target{App: "shop", Environment: "stage", Resource: "server"}
	o := artifact.Origin{ID: "o", ArtifactID: "image", LocationID: "loc", ApplicationID: "shop", ActorID: "builder", Source: artifact.Source{Kind: artifact.CI, ID: "build", Revision: "abc"}, Output: artifact.Output{Name: "image", Kind: artifact.Image, Location: artifact.Location{RepositoryID: "images", Path: "shop/server"}, Version: "latest", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("bytes"))), Platform: "linux/amd64"}}
	return &fixture{outputs: outputs{"image": o}, origins: map[string]artifact.Origin{"o": o}, target: target, data: "bytes", rules: d.Rules{Target: target, Config: "stage-1", Capability: "deploy-v1", Implementation: "binding-v1", ApprovalPolicy: "approval-1", PermissionPolicy: "access-1", Inputs: []d.Input{{Name: "server", Kind: artifact.Image, Platform: "linux/amd64"}}}}
}
func (f *fixture) Authorize(_ context.Context, u user.User, a Action, t d.Target) error {
	if a == f.deny || t.App != "shop" || a == Approve && u.ID != reviewer.ID {
		return ErrDenied
	}
	return nil
}
func (f *fixture) Rules(_ context.Context, t d.Target) (d.Rules, error) { return f.rules, nil }
func (f *fixture) EligibleOrigin(_ context.Context, _ user.User, app, id string) (artifact.Origin, error) {
	o := f.origins[id]
	if f.untrusted || o.ApplicationID != app {
		return artifact.Origin{}, ErrDenied
	}
	return o, nil
}
func (f *fixture) OpenFile(context.Context, artifact.FilePin) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(f.data)), nil
}
func (f *fixture) OpenImage(_ context.Context, p artifact.ImagePin) (io.ReadCloser, error) {
	if !strings.Contains(p.Reference, "@sha256:") || f.data == "" {
		return nil, ErrUnavailable
	}
	return io.NopCloser(strings.NewReader(f.data)), nil
}
func (f *fixture) gate() Gate { return Gate{Access: f, Catalog: f, Reader: f} }

func TestFreeze(t *testing.T) {
	freeze := func(f *fixture) (d.Snapshot, error) {
		return f.gate().freeze(t.Context(), operator, f.target, "stage-1", []d.Selection{{Input: "server", OriginID: "o"}})
	}
	s, err := freeze(newFixture())
	if err != nil || len(s.Pins) != 1 || s.Pins[0].OriginID != "o" {
		t.Fatal(s, err)
	}
	for _, change := range []func(*fixture){
		func(f *fixture) { f.deny = Deploy },
		func(f *fixture) { f.data = "changed" },
		func(f *fixture) { f.data = "" },
		func(f *fixture) { f.untrusted = true },
		func(f *fixture) { f.rules.Target.Environment = "prod" },
		func(f *fixture) { f.rules.Inputs[0].Platform = "linux/arm64" },
		func(f *fixture) { f.rules.Inputs[0] = d.Input{Name: "server", Kind: artifact.File, Format: "jar"} },
	} {
		f := newFixture()
		change(f)
		if s, err := freeze(f); err == nil || len(s.Pins) != 0 {
			t.Fatal(s, err)
		}
	}
}
