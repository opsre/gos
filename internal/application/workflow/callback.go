package workflow

import (
	"context"
	"errors"

	w "gos/internal/domain/workflow"
)

// Record is for a trusted adapter after authentication and normalization,
// never for a raw webhook body. A replay must not increment the run version.
func (rt Runtime) Record(ctx context.Context, app, run, id string, event w.Event) (w.Run, error) {
	replay := errors.New("already recorded")
	for range 4 {
		_, r, err := rt.Store.LoadRun(ctx, app, run)
		if err != nil {
			return w.Run{}, err
		}
		updated, err := rt.Store.Update(ctx, app, run, r.Version, func(p w.Plan, current *w.Run) error {
			changed, err := p.Apply(current, id, event)
			if err != nil {
				return err
			}
			if !changed {
				return replay
			}
			return nil
		})
		if err == replay {
			return r, nil
		}
		if err != w.ErrConflict {
			return updated, err
		}
	}
	return w.Run{}, w.ErrConflict
}
