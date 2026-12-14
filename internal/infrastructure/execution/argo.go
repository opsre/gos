package execution

import (
	"context"
	"regexp"

	e "gos/internal/domain/execution"
)

var revision = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// ArgoAPI is scoped to one instance. The transport must correlate the
// operation to this attempt; an uncorrelated old Healthy status is not proof.
type ArgoAPI interface {
	Sync(ctx context.Context, application, commit, attempt string) error
	Status(ctx context.Context, application string) (ArgoStatus, error)
}
type ArgoStatus struct {
	Application, Attempt              string
	OperationRevision, ActualRevision string
	Phase, Sync, Health               string
}

type Argo struct {
	API          ArgoAPI
	Applications map[string]string
}

func (a *Argo) Features() e.Features { return e.Features{Observe: true, Reconcile: true} }
func (a *Argo) Reconcile(ctx context.Context, r e.Reference) (e.Observation, error) {
	return a.Observe(ctx, r)
}

// sync is internal to the approved GitOps operation, never directly callable
// from a workflow with an arbitrary revision.
func (a *Argo) sync(ctx context.Context, r e.Reference) e.Submission {
	if !a.valid(r) {
		return e.Submission{Outcome: e.Rejected}
	}
	if err := a.API.Sync(ctx, r.ID, r.Revision, r.Attempt); err != nil {
		return e.Submission{Outcome: e.Unknown, Ref: r}
	}
	return e.Submission{Outcome: e.Accepted, Ref: r}
}
func (a *Argo) valid(r e.Reference) bool {
	return a != nil && a.API != nil && r.ID != "" && r.Attempt != "" && a.Applications[r.Operation] == r.ID && revision.MatchString(r.Revision)
}
func (a *Argo) Observe(ctx context.Context, r e.Reference) (e.Observation, error) {
	obs := e.Observation{Ref: r, State: e.Uncertain}
	if !a.valid(r) {
		return obs, e.ErrReference
	}
	s, err := a.API.Status(ctx, r.ID)
	if err != nil {
		return obs, e.ErrUnavailable
	}
	if s.Application != r.ID {
		return obs, e.ErrReference
	}
	obs.Native = s.Phase
	obs.Sync = s.Sync
	obs.Health = s.Health
	obs.ActualRevision = s.ActualRevision
	if s.Attempt != r.Attempt || s.OperationRevision != r.Revision {
		return obs, nil
	}
	switch s.Phase {
	case "Failed", "Error":
		obs.State = e.Failed
	case "Running", "Terminating":
		obs.State = e.Running
	case "Succeeded":
		if s.ActualRevision != r.Revision {
			return obs, nil
		}
		switch {
		case s.Health == "Degraded":
			obs.State = e.Failed
		case s.Sync == "Synced" && s.Health == "Healthy":
			obs.State = e.Succeeded
		case s.Health == "Progressing" || s.Sync == "OutOfSync":
			obs.State = e.Running
		}
	}
	return obs, nil
}
