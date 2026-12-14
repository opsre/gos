package usecase

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"gos/internal/domain/application"
	"gos/internal/domain/artifact"
	"gos/internal/domain/user"
	"gos/internal/infrastructure/persistence/sqlrepo"
)

type artifactFixture struct {
	allow, data, failure, lastReference string
}

func (f *artifactFixture) HasPermission(_ context.Context, u user.User, code, scope, id string) (bool, error) {
	return code == f.allow && scope == "application" && id == "app", nil
}
func (f *artifactFixture) GetByID(_ context.Context, id string) (application.Application, error) {
	return application.Application{ID: id, Status: application.StatusActive}, nil
}
func (f *artifactFixture) OpenFile(_ context.Context, p artifact.FilePin) (io.ReadCloser, error) {
	f.lastReference = p.Location.Path
	return f.read()
}
func (f *artifactFixture) OpenImage(_ context.Context, p artifact.ImagePin) (io.ReadCloser, error) {
	f.lastReference = p.Reference
	return f.read()
}
func (f *artifactFixture) read() (io.ReadCloser, error) {
	switch f.failure {
	case "open":
		return nil, errors.New("no access")
	case "read":
		return io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)), nil
	}
	return io.NopCloser(strings.NewReader(f.data)), nil
}

func newArtifactFixture(t *testing.T) (*ArtifactManager, *artifactFixture, user.User, artifact.Origin) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	repo := sqlrepo.NewArtifactRegistry(db, "sqlite")
	if err := repo.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	f := &artifactFixture{allow: "artifact.verify", data: "original"}
	actor := user.User{ID: "reviewer", Status: user.StatusActive}
	m := NewArtifactManager(repo, f, f, repo, []artifact.Binding{
		{ApplicationID: "app", RepositoryID: "files", Kind: artifact.File},
		{ApplicationID: "app", RepositoryID: "images", Kind: artifact.Image},
	})
	req := artifact.Registration{ApplicationID: "app", ActorID: "author", Source: artifact.Source{Kind: artifact.External, ID: "import1"}, RequestKey: "request1",
		Outputs: []artifact.Output{{Name: "file", Kind: artifact.File, Format: "jar", Location: artifact.Location{RepositoryID: "files", Path: "app.jar"}, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(f.data)))}}}
	got, err := repo.Register(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := repo.GetOrigin(t.Context(), "app", got.Results[0].OriginID)
	if err != nil {
		t.Fatal(err)
	}
	return m, f, actor, origin
}

func TestArtifactIntegrity(t *testing.T) {
	m, f, actor, o := newArtifactFixture(t)
	ctx := t.Context()
	initial, err := m.registry.CurrentCheck(ctx, "app", o.ID)
	if err != nil || initial.State != artifact.Pending {
		t.Fatal(initial, err)
	}
	for _, tc := range []struct {
		data, failure string
		want          artifact.CheckState
	}{
		{"original", "", artifact.ContentMatched},
		{"tampered", "", artifact.Mismatch},
		{"", "read", artifact.Unavailable},
		{"", "open", artifact.Unavailable},
	} {
		f.data, f.failure = tc.data, tc.failure
		c, err := m.VerifyContent(ctx, actor, "app", o.ID, f)
		if err != nil || c.State != tc.want || c.CheckedBy != actor.ID || c.LocationID != o.LocationID {
			t.Fatal(c, err)
		}
		latest, err := m.registry.CurrentCheck(ctx, "app", o.ID)
		if err != nil || latest != c {
			t.Fatal(latest, err)
		}
		if _, err := m.registry.AppendCheck(ctx, "app", initial.ID, c); !errors.Is(err, artifact.ErrConflict) {
			t.Fatal("accepted stale check", err)
		}
	}
	f.allow = "artifact.view"
	if _, err := m.VerifyContent(ctx, actor, "app", o.ID, f); !errors.Is(err, ErrArtifactForbidden) {
		t.Fatal(err)
	}
}

func TestArtifactImageIntegrity(t *testing.T) {
	m, f, actor, o := newArtifactFixture(t)
	req := artifact.Registration{ApplicationID: "app", ActorID: "bot", Source: artifact.Source{Kind: artifact.CI, ID: "run1"}, RequestKey: "r1",
		Outputs: []artifact.Output{{Name: "image", Kind: artifact.Image, Location: artifact.Location{RepositoryID: "images", Path: "org/server"}, SHA256: o.Output.SHA256, Version: "latest"}}}
	rec, err := m.registry.Register(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.VerifyContent(t.Context(), actor, "app", rec.Results[0].OriginID, f)
	if err != nil || c.State != artifact.ContentMatched || f.lastReference != "org/server@sha256:"+o.Output.SHA256 {
		t.Fatal(c, err, f.lastReference)
	}
}

type testProof struct {
	origin  string
	expires time.Time
}

func (p testProof) VerifySource(_ context.Context, o artifact.Origin, c artifact.Check) (string, time.Time, error) {
	if o.ID != p.origin || o.LocationID != c.LocationID {
		return "", time.Time{}, errors.New("unrelated proof")
	}
	return "evidence-1", p.expires, nil
}

func TestArtifactTrust(t *testing.T) {
	m, f, actor, o := newArtifactFixture(t)
	ctx := t.Context()
	expiry := time.Now().UTC().Add(time.Hour)
	proof := testProof{o.ID, expiry}
	self := actor
	self.ID = o.ActorID
	if _, err := m.VerifyOrigin(ctx, self, "app", o.ID, f, proof); !errors.Is(err, ErrArtifactForbidden) {
		t.Fatal(err)
	}
	for _, bad := range []SourceVerifier{nil, testProof{"other", expiry}, testProof{o.ID, time.Now().Add(-time.Hour)}} {
		c, err := m.VerifyOrigin(ctx, actor, "app", o.ID, f, bad)
		if err != nil || c.State != artifact.Untrusted || c.Allows(o, time.Now()) {
			t.Fatal(c, err)
		}
	}
	c, err := m.VerifyOrigin(ctx, actor, "app", o.ID, f, proof)
	if err != nil || c.State != artifact.Verified || !c.Allows(o, time.Now()) || c.Allows(o, expiry) {
		t.Fatal(c, err)
	}
	saved, err := m.registry.CurrentCheck(ctx, "app", o.ID)
	if err != nil || saved != c {
		t.Fatal(saved, err)
	}
	req := artifact.Registration{ApplicationID: "app", ActorID: "other", Source: artifact.Source{Kind: artifact.External, ID: "batch2"}, RequestKey: "new", Outputs: []artifact.Output{o.Output}}
	receipt, err := m.registry.Register(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.registry.GetOrigin(ctx, "app", receipt.Results[0].OriginID)
	if err != nil || second.ArtifactID != o.ArtifactID || c.Allows(second, time.Now()) {
		t.Fatal(second, err)
	}
	other, err := m.VerifyOrigin(ctx, actor, "app", second.ID, f, proof)
	if err != nil || other.State != artifact.Untrusted {
		t.Fatal(other, err)
	}
	f.failure = "open"
	latest, err := m.VerifyOrigin(ctx, actor, "app", o.ID, f, proof)
	if err != nil || latest.State != artifact.Unavailable || latest.Allows(o, time.Now()) {
		t.Fatal(latest, err)
	}
}

func TestArtifactLifecycle(t *testing.T) {
	m, f, actor, o := newArtifactFixture(t)
	ctx := t.Context()
	f.allow = "artifact.view"
	if _, err := m.EligibleOrigin(ctx, actor, "app", o.ID); !errors.Is(err, ErrArtifactForbidden) {
		t.Fatal(err)
	}
	f.allow = "artifact.verify"
	c, err := m.VerifyOrigin(ctx, actor, "app", o.ID, f, testProof{o.ID, time.Now().UTC().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	f.allow = "artifact.view"
	if _, err := m.EligibleOrigin(ctx, actor, "app", o.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Disable(ctx, actor, "app", o.ArtifactID); !errors.Is(err, ErrArtifactForbidden) {
		t.Fatal(err)
	}
	f.allow = "artifact.disable"
	for range 2 {
		if err := m.Disable(ctx, actor, "app", o.ArtifactID); err != nil {
			t.Fatal(err)
		}
	}
	f.allow = "artifact.view"
	if _, err := m.EligibleOrigin(ctx, actor, "app", o.ID); !errors.Is(err, ErrArtifactForbidden) {
		t.Fatal(err)
	}
	historical, err := m.registry.CurrentCheck(ctx, "app", o.ID)
	if err != nil || historical != c {
		t.Fatal(err, historical)
	}
	orig, err := m.registry.GetOrigin(ctx, "app", o.ID)
	if err != nil || orig.ArtifactID != o.ArtifactID || orig.Output.SHA256 != o.Output.SHA256 {
		t.Fatal(orig, err)
	}
}
