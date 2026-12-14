package delivery

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"

	"gos/internal/application/usecase"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

var (
	ErrDenied      = errors.New("delivery access denied")
	ErrUnavailable = errors.New("artifact unavailable or content changed")
	ErrChanged     = errors.New("deployment approval no longer matches")
)

type Action string

const (
	Create  Action = "create"
	Build   Action = "build"
	Approve Action = "approve"
	Deploy  Action = "deploy"
	View    Action = "view"
)

// Access must check the live identity, app, environment, target and action.
// It must not trust roles, versions or input contracts supplied by a client.
type Access interface {
	Authorize(context.Context, user.User, Action, d.Target) error
	Rules(context.Context, d.Target) (d.Rules, error)
}

type Catalog interface {
	Outputs
	EligibleOrigin(context.Context, user.User, string, string) (artifact.Origin, error)
}

type Gate struct {
	Access  Access
	Catalog Catalog
	Reader  usecase.ContentReader
}

func (g Gate) authorize(ctx context.Context, u user.User, a Action, t d.Target) error {
	if g.Access == nil || !d.ValidID(u.ID) || len(u.ID) > 64 || u.Status != user.StatusActive || !t.Valid() {
		return ErrDenied
	}
	return g.Access.Authorize(ctx, u, a, t)
}

func (g Gate) rules(ctx context.Context, t d.Target) (d.Rules, error) {
	r, err := g.Access.Rules(ctx, t)
	if err != nil {
		return d.Rules{}, err
	}
	if !r.Valid(t) {
		return d.Rules{}, ErrDenied
	}
	r.Inputs = slices.Clone(r.Inputs)
	slices.SortFunc(r.Inputs, func(a, b d.Input) int { return cmp.Compare(a.Name, b.Name) })
	return r, nil
}

func (g Gate) freeze(ctx context.Context, u user.User, t d.Target, config string, selected []d.Selection) (d.Snapshot, error) {
	if err := g.authorize(ctx, u, Deploy, t); err != nil {
		return d.Snapshot{}, err
	}
	r, err := g.rules(ctx, t)
	if err != nil {
		return d.Snapshot{}, err
	}
	if config != r.Config {
		return d.Snapshot{}, ErrChanged
	}
	picks, err := d.MapInputs(r.Inputs, selected, nil)
	if err != nil {
		return d.Snapshot{}, err
	}
	if g.Catalog == nil || g.Reader == nil {
		return d.Snapshot{}, ErrDenied
	}
	spec := map[string]d.Input{}
	for _, i := range r.Inputs {
		spec[i.Name] = i
	}
	s := d.Snapshot{Rules: r}
	for _, p := range picks {
		o, err := g.Catalog.EligibleOrigin(ctx, u, t.App, p.OriginID)
		if err != nil {
			return d.Snapshot{}, err
		}
		if o.ID != p.OriginID {
			return d.Snapshot{}, ErrDenied
		}
		pin, err := d.PinOrigin(t.App, spec[p.Input], o)
		if err != nil {
			return d.Snapshot{}, err
		}
		check, err := usecase.InspectArtifact(ctx, o, g.Reader)
		if err != nil {
			return d.Snapshot{}, err
		}
		if check.State != artifact.ContentMatched {
			return d.Snapshot{}, ErrUnavailable
		}
		s.Pins = append(s.Pins, pin)
	}
	// Reading later inputs may take time. Recheck the whole set after I/O:
	// expiration or revocation of an earlier item must block the batch.
	if err := g.authorize(ctx, u, Deploy, t); err != nil {
		return d.Snapshot{}, err
	}
	current, err := g.rules(ctx, t)
	if err != nil {
		return d.Snapshot{}, err
	}
	if !reflect.DeepEqual(current, r) {
		return d.Snapshot{}, ErrChanged
	}
	for _, pin := range s.Pins {
		o, err := g.Catalog.EligibleOrigin(ctx, u, t.App, pin.OriginID)
		if err != nil {
			return d.Snapshot{}, err
		}
		live, err := d.PinOrigin(t.App, spec[pin.Input], o)
		if err != nil || live != pin {
			return d.Snapshot{}, ErrChanged
		}
	}
	return s, nil
}
