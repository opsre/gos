// Package workflow coordinates internal scheduling. It is not a public API.
package workflow

import (
	"context"

	"gos/internal/application/usecase"
	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

type Origins interface {
	EligibleOrigin(context.Context, user.User, string, string) (artifact.Origin, error)
}

type Artifacts struct {
	Catalog Origins
	Reader  usecase.ContentReader
}

func (a Artifacts) Verify(ctx context.Context, u user.User, b c.Binding, in w.Inputs) error {
	if b.Validate() != nil || b.Definition.Inputs.ValidateValues(in.Values, in.Pins) != nil {
		return w.ErrInvalid
	}
	if len(in.Pins) == 0 {
		return nil
	}
	if a.Catalog == nil || a.Reader == nil {
		return w.ErrBlocked
	}
	spec := map[string]d.Input{}
	for _, i := range b.Definition.Inputs.Artifacts {
		spec[i.Name] = i
	}
	// Eligibility can change while reading bytes. Recheck the entire set
	// after I/O, never substitute another location with the same digest.
	for pass := 0; pass < 2; pass++ {
		for _, pin := range in.Pins {
			origin, err := a.Catalog.EligibleOrigin(ctx, u, b.Target.App, pin.OriginID)
			if err != nil {
				return err
			}
			live, err := d.PinOrigin(b.Target.App, spec[pin.Input], origin)
			if err != nil || live != pin {
				return w.ErrBlocked
			}
			if pass == 0 {
				check, err := usecase.InspectArtifact(ctx, origin, a.Reader)
				if err != nil || check.State != artifact.ContentMatched {
					return w.ErrBlocked
				}
			}
		}
	}
	return nil
}
