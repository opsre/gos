// Package execution defines provider-neutral operations on a single attempt.
// Only the platform may construct a request. No operation implies a retry.
package execution

import (
	"context"
	"errors"

	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
)

var (
	ErrUnsupported = errors.New("unsupported executor operation")
	ErrUnavailable = errors.New("executor unavailable")
	ErrReference   = errors.New("invalid execution reference")
	ErrConflict    = errors.New("duplicate executor instance")
)

type Features struct {
	Observe, Cancel, Reconcile, Logs bool
}

type Request struct {
	Attempt string
	Binding c.Binding
	Args    c.Arguments
}

// Reference belongs to a single attempt and a pinned binding. Native IDs
// are not URLs; each adapter validates its own reference shape.
type Reference struct {
	Attempt         string
	BindingRevision string
	ID              string
	Revision        string
	Operation       string
}

func (r Request) Reference(id, revision string) Reference {
	return Reference{r.Attempt, r.Binding.Revision(), id, revision, r.Binding.Implementation.Operation}
}
func (r Reference) Matches(req Request) bool {
	return d.ValidID(r.Attempt) && r.Attempt == req.Attempt && r.Operation == req.Binding.Implementation.Operation && r.BindingRevision == req.Binding.Revision() && d.ValidID(r.ID) && (r.Revision == "" || d.ValidID(r.Revision))
}

type Outcome string

const (
	Unknown  Outcome = "unknown"
	Accepted Outcome = "accepted"
	Rejected Outcome = "rejected"
)

type Submission struct {
	Outcome Outcome
	Ref     Reference
}

func (s Submission) Normalize(r Request) Submission {
	if s.Outcome == Rejected && s.Ref == (Reference{}) {
		return s
	}
	if (s.Outcome == Accepted || s.Outcome == Unknown) && s.Ref.Matches(r) {
		return s
	}
	return Submission{Outcome: Unknown}
}

type Observation struct {
	Ref            Reference
	State          State
	Native         string
	Sync           string
	Health         string
	ActualRevision string
	Steps          []c.Step
}
type State string

const (
	Uncertain State = "unknown"
	Queued    State = "queued"
	Running   State = "running"
	Succeeded State = "succeeded"
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

type Executor interface {
	Features() Features
	Submit(context.Context, Request) Submission
	Observe(context.Context, Reference) (Observation, error)
}
type Canceller interface {
	Cancel(context.Context, Reference) error
}
type Reconciler interface {
	Reconcile(context.Context, Reference) (Observation, error)
}
