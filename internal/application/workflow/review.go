package workflow

import (
	"context"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

// Proofs must reauthorize the reviewer and correlate the evidence with the
// exact provider instance and attempt key; never echo user-supplied results.
type Proofs interface {
	Verify(context.Context, user.User, c.Binding, string, string) (e.Reference, error)
}

func (rt Runtime) Review(ctx context.Context, u user.User, app, run, node, evidence string, proofs Proofs) (w.Run, error) {
	if proofs == nil || !d.ValidID(evidence) || u.Status != user.StatusActive || !d.ValidID(u.ID) {
		return w.Run{}, w.ErrBlocked
	}
	p, r, err := rt.Store.LoadRun(ctx, app, run)
	if err != nil {
		return w.Run{}, err
	}
	n := r.Nodes[node]
	if n == nil || n.Phase != w.Review || n.Current() == nil {
		return w.Run{}, w.ErrBlocked
	}
	ref, err := proofs.Verify(ctx, u, p.Binding(node), n.Current().ID, evidence)
	if err != nil {
		return w.Run{}, err
	}
	return rt.Store.Update(ctx, app, run, r.Version, func(p w.Plan, r *w.Run) error {
		return p.Attach(r, node, w.ReviewRecord{Actor: u.ID, Evidence: evidence, At: rt.now(), Reference: ref})
	})
}
