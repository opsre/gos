package delivery

import (
	"context"
	"errors"

	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

// Detail never queries a live tag or refreshes an external execution.
// Named outputs are separate from the precise subset consumed by CD.
type Detail struct {
	Order   d.Order
	Outputs map[string]artifact.Origin
	Notice  string
}

func (s Service) Detail(ctx context.Context, u user.User, app, id string) (Detail, error) {
	o, err := s.load(ctx, u, app, id, View)
	if err != nil {
		return Detail{}, err
	}
	result := Detail{Order: o, Notice: o.RollbackNotice()}
	if o.Attempt != "" && (o.State == d.Built || o.State == d.Succeeded || o.Deployment != "") {
		if s.Gate.Catalog == nil {
			return Detail{}, ErrDenied
		}
		out, err := s.Gate.Catalog.BuildOutputs(ctx, u, app, o.Attempt, o.Request.Outputs)
		if err != nil {
			if o.State == d.Built && errors.Is(err, artifact.ErrMissingOutput) {
				return result, nil
			}
			return Detail{}, err
		}
		result.Outputs = out
	}
	return result, nil
}
