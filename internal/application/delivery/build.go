// Package delivery provides v2 business operations, not a scheduler.
// Only trusted platform ports report execution outcomes.
package delivery

import (
	"context"
	"errors"
	"slices"

	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

var ErrBuild = errors.New("missing or unsuccessful build attempt")

func (s Service) outputs(ctx context.Context, u user.User, o d.Order) (map[string]artifact.Origin, error) {
	r := o.Request
	result := BuildResult{ApplicationID: r.Target.App, AttemptID: o.Attempt, Revision: r.Revision, Succeeded: o.State == d.Built || o.State == d.Succeeded}
	return ResolveBuild(ctx, s.Gate.Catalog, u, r.Target.App, o.Attempt, r.Revision, r.Outputs, result)
}

type BuildResult struct {
	ApplicationID string
	AttemptID     string
	Revision      string
	Succeeded     bool
}

type Outputs interface {
	BuildOutputs(ctx context.Context, actor user.User, appID, attempt string, names []string) (map[string]artifact.Origin, error)
}

// ResolveBuild joins the declared output set to one successful attempt. It
// must not substitute another attempt with the same revision or a later tag.
func ResolveBuild(ctx context.Context, catalog Outputs, actor user.User, app, attempt, revision string, names []string, result BuildResult) (map[string]artifact.Origin, error) {
	if catalog == nil || app == "" || attempt == "" || revision == "" || !result.Succeeded || result.ApplicationID != app || result.AttemptID != attempt || result.Revision != revision {
		return nil, ErrBuild
	}
	if len(names) > 100 {
		return nil, artifact.ErrInvalid
	}
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || seen[name] {
			return nil, artifact.ErrInvalid
		}
		seen[name] = true
	}
	out, err := catalog.BuildOutputs(ctx, actor, app, attempt, slices.Clone(names))
	if err != nil {
		return nil, err
	}
	if len(out) != len(names) {
		return nil, artifact.ErrMissingOutput
	}
	for _, name := range names {
		o := out[name]
		if o.ID == "" || o.ArtifactID == "" || o.LocationID == "" || o.ApplicationID != app || o.Output.Name != name || o.Source != (artifact.Source{Kind: artifact.CI, ID: attempt, Revision: revision}) {
			return nil, artifact.ErrMissingOutput
		}
	}
	return out, nil
}
