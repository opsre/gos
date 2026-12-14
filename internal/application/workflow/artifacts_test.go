package workflow

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"testing"

	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

type fileCatalog struct {
	origin  artifact.Origin
	content string
	revoke  bool
}

func (f *fileCatalog) EligibleOrigin(context.Context, user.User, string, string) (artifact.Origin, error) {
	if f.origin.ID == "" {
		return artifact.Origin{}, w.ErrBlocked
	}
	return f.origin, nil
}
func (f *fileCatalog) OpenFile(context.Context, artifact.FilePin) (io.ReadCloser, error) {
	if f.revoke {
		f.origin.ID = ""
	}
	return io.NopCloser(strings.NewReader(f.content)), nil
}
func (*fileCatalog) OpenImage(context.Context, artifact.ImagePin) (io.ReadCloser, error) {
	return nil, w.ErrBlocked
}
func TestVerify(t *testing.T) {
	f := &fileCatalog{content: "jar", origin: artifact.Origin{ID: "origin", ApplicationID: "app", ActorID: "actor", ArtifactID: "blob", LocationID: "loc", Source: artifact.Source{Kind: artifact.CI, ID: "try", Revision: "abc"}, Output: artifact.Output{Name: "jar", Kind: artifact.File, Format: "jar", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("jar"))), Location: artifact.Location{RepositoryID: "repo", Path: "dist/app.jar"}}}}
	spec := d.Input{Name: "pkg", Kind: artifact.File, Format: "jar"}
	pin, err := d.PinOrigin("app", spec, f.origin)
	if err != nil {
		t.Fatal(err)
	}
	ref := c.Ref{Key: "publish", Version: "v1"}
	b := c.Binding{Target: d.Target{App: "app", Environment: "test", Resource: "api"}, Definition: c.Definition{Ref: ref, Category: c.Deploy, Title: "deploy", Inputs: c.Schema{Artifacts: []d.Input{spec}}}, Mapping: []c.Mapping{{Key: "pkg", Native: "PKG"}}, Implementation: c.Implementation{Ref: ref, Contract: ref, Adapter: "fake", Operation: "deploy"}, Instance: c.Instance{Ref: ref, Adapter: "fake", CredentialRef: "ref"}}
	verify := func() error {
		return (Artifacts{f, f}).Verify(t.Context(), user.User{}, b, w.Inputs{Pins: []d.Pin{pin}})
	}
	if err = verify(); err != nil {
		t.Fatal(err)
	}
	f.content = "changed"
	if verify() == nil {
		t.Fatal("content")
	}
	f.content = "jar"
	f.origin.ArtifactID = "different"
	if verify() == nil {
		t.Fatal("identity")
	}
	f.origin.ArtifactID = "blob"
	f.revoke = true
	if verify() == nil {
		t.Fatal("revoked")
	}
}
