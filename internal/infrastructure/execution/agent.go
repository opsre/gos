package execution

import (
	"context"
	"gos/internal/domain/agent"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
)

// TaskPort refers only to platform-bound operations. No arbitrary commands,
// scripts or AI agent decisions are part of the execution protocol.
type TaskPort interface {
	Accept(context.Context, e.Request) error
	Inspect(context.Context, e.Reference) (Task, error)
}
type Task struct {
	Reference e.Reference
	Status    agent.TaskStatus
}
type Agent struct{ Port TaskPort }

func (a Agent) Features() e.Features { return e.Features{Observe: true, Reconcile: true} }
func (a Agent) Submit(ctx context.Context, r e.Request) e.Submission {
	if a.Port == nil || r.Binding.Instance.Adapter != "agent" || !d.ValidID(r.Attempt) || ctx.Err() != nil {
		return e.Submission{Outcome: e.Rejected}
	}
	ref := r.Reference(r.Attempt, "")
	if err := a.Port.Accept(ctx, r); err != nil {
		return e.Submission{Outcome: e.Unknown, Ref: ref}
	}
	return e.Submission{Outcome: e.Accepted, Ref: ref}
}
func (a Agent) Observe(ctx context.Context, r e.Reference) (e.Observation, error) {
	obs := e.Observation{Ref: r, State: e.Uncertain}
	if a.Port == nil || r.ID != r.Attempt || !d.ValidID(r.ID) {
		return obs, e.ErrReference
	}
	t, err := a.Port.Inspect(ctx, r)
	if err != nil {
		return obs, e.ErrUnavailable
	}
	if t.Reference != r {
		return obs, e.ErrReference
	}
	obs.Native = string(t.Status)
	switch t.Status {
	case agent.TaskStatusPending, agent.TaskStatusQueued:
		obs.State = e.Queued
	case agent.TaskStatusClaimed, agent.TaskStatusRunning:
		obs.State = e.Running
	case agent.TaskStatusSuccess:
		obs.State = e.Succeeded
	case agent.TaskStatusFailed:
		obs.State = e.Failed
	case agent.TaskStatusCancelled:
		obs.State = e.Cancelled
	}
	return obs, nil
}
func (a Agent) Reconcile(ctx context.Context, r e.Reference) (e.Observation, error) {
	return a.Observe(ctx, r)
}
