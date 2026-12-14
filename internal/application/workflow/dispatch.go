package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	ac "gos/internal/application/capability"
	ax "gos/internal/application/execution"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

// Intent covers the resolved inputs, including CI output identities which
// were not known when the workflow was published.
type Intent struct {
	Start                                w.Start
	Run, Node, PlanHash, BindingRevision string
	Inputs                               w.Inputs
}

func (i Intent) Fingerprint(policy string) string {
	data, _ := json.Marshal(struct {
		Intent Intent
		Policy string
	}{i, policy})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

type Decision struct {
	Policy                  string
	Required                bool
	ApprovedBy, Fingerprint string
}

// Admission must resolve live order status, permissions and approval from
// trusted platform state. Return an error on revocation or ambiguous status.
type Admission interface {
	Check(context.Context, user.User, Intent) (Decision, error)
}

type Scheduler struct {
	Runtime
	Center    ac.Center
	Registry  *ax.Registry
	Artifacts Artifacts
	Admission Admission
	Results   Results
}

func (s Scheduler) admit(ctx context.Context, u user.User, b c.Binding, i Intent) (string, error) {
	if s.Admission == nil || s.Registry == nil || u.ID != i.Start.ActorID {
		return "", w.ErrBlocked
	}
	if err := s.Center.Recheck(ctx, u, b); err != nil {
		return "", err
	}
	if err := s.Artifacts.Verify(ctx, u, b, i.Inputs); err != nil {
		return "", err
	}
	copy := i
	copy.Inputs = i.Inputs.Clone()
	decision, err := s.Admission.Check(ctx, u, copy)
	if err != nil {
		return "", err
	}
	if !d.ValidID(decision.Policy) {
		return "", w.ErrBlocked
	}
	hash := i.Fingerprint(decision.Policy)
	if decision.Required || b.Definition.Category == c.Deploy {
		if !d.ValidID(decision.ApprovedBy) || decision.ApprovedBy == u.ID || decision.Fingerprint != hash {
			return "", w.ErrBlocked
		}
	}
	return hash, nil
}

// Dispatch is the sole v2 submit operation. The caller cannot pass provider
// arguments or a previous lease. Losing a write after Submit is not a retry.
func (s Scheduler) Dispatch(ctx context.Context, u user.User, app, run, id string) (w.Run, error) {
	p, r, err := s.Store.LoadRun(ctx, app, run)
	if err != nil {
		return w.Run{}, err
	}
	if s.now() < r.Start.NotBefore || r.Paused || r.CancelRequested {
		return w.Run{}, w.ErrBlocked
	}
	in, err := p.Resolve(&r, id)
	if err != nil {
		return w.Run{}, err
	}
	b := p.Binding(id)
	intent := Intent{r.Start, r.ID, id, r.PlanHash, b.Revision(), in}
	hash, err := s.admit(ctx, u, b, intent)
	if err != nil {
		return w.Run{}, err
	}
	r, err = s.Store.Update(ctx, app, run, r.Version, func(p w.Plan, r *w.Run) error {
		if r.Nodes[id].Phase != w.Ready {
			return w.ErrBlocked
		}
		if _, err := p.Acquire(r, id, s.Worker, s.now(), 30); err != nil {
			return err
		}
		r.Nodes[id].Current().AdmissionHash = hash
		return nil
	})
	if err != nil {
		return w.Run{}, err
	}
	a := r.Nodes[id].Current()
	token := claim{app, run, id, a.ID, a.Lease}
	session := ax.Session{Center: s.Center, Registry: s.Registry, Binding: b, Attempt: a.ID}
	result := e.Submission{Outcome: e.Rejected}
	verified, err := s.admit(ctx, u, b, intent)
	if err == nil && verified != a.AdmissionHash {
		err = w.ErrBlocked
	}
	if err == nil {
		_, live, readErr := s.Store.LoadRun(ctx, app, run)
		if readErr != nil {
			return w.Run{}, readErr
		}
		n := live.Nodes[id]
		if live.CancelRequested || live.Paused || n.Phase != w.Submitting || !n.Current().OwnedBy(token.lease, s.now()) || n.Current().ID != a.ID {
			err = w.ErrBlocked
		} else {
			result, err = session.Submit(ctx, u, a.Inputs.Values, a.Inputs.Pins)
		}
	}
	updated, saveErr := s.save(ctx, token, func(p w.Plan, r *w.Run) error {
		return p.Submitted(r, id, a.ID, result)
	})
	if saveErr != nil {
		return w.Run{}, saveErr
	}
	return updated, err
}
