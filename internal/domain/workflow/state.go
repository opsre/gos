package workflow

import (
	"crypto/sha256"
	"fmt"

	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
)

type Phase string

const (
	Pending    Phase = "pending"
	Ready      Phase = "ready"
	Submitting Phase = "submitting"
	Active     Phase = "active"
	Review     Phase = "review"
	Success    Phase = "success"
	Failed     Phase = "failed"
	Cancelled  Phase = "cancelled"
	Skipped    Phase = "skipped"
	Blocked    Phase = "blocked"
)

func (s Phase) Terminal() bool {
	switch s {
	case Success, Failed, Cancelled, Skipped, Blocked:
		return true
	}
	return false
}
func (s Phase) InFlight() bool { return s == Submitting || s == Active || s == Review }

type Progress struct {
	Phase    Phase
	Decision *Decision
	Attempts []Attempt
}

type Attempt struct {
	ID            string
	Inputs        Inputs
	Observation   e.Observation
	Outputs       Inputs
	Retryable     bool
	AdmissionHash string
	Events        map[string]string
	StartedAt     int64
	TimedOutAt    int64
	Lease         Lease
	Reviews       []ReviewRecord
}

func (n *Progress) Current() *Attempt {
	if n == nil || len(n.Attempts) == 0 {
		return nil
	}
	return &n.Attempts[len(n.Attempts)-1]
}

func (p Plan) Start(id string, s Start) (Run, error) {
	if !s.Valid() || !d.ValidID(id) || p.hash == "" || p.app != s.App {
		return Run{}, ErrInvalid
	}
	r := Run{Start: s, ID: id, Definition: p.ref, PlanHash: p.hash, Version: 1, Nodes: map[string]*Progress{}}
	for _, key := range p.order {
		r.Nodes[key] = &Progress{Phase: Pending}
	}
	return r, nil
}

// Attempt IDs double as stable external request keys, never as a retry grant.
func (r *Run) begin(id string, in Inputs) string {
	n := r.Nodes[id]
	key := fmt.Sprintf("try-%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s/%d", r.Start.App, r.ID, id, len(n.Attempts)+1))))
	n.Phase = Submitting
	n.Attempts = append(n.Attempts, Attempt{ID: key, Inputs: in})
	return key
}

func (p Plan) Submitted(r *Run, id, key string, result e.Submission) error {
	if !p.matches(r) {
		return ErrInvalid
	}
	n := r.Nodes[id]
	a := n.Current()
	if a == nil || a.ID != key || n.Phase != Submitting {
		return ErrConflict
	}
	result = result.Normalize(e.Request{Attempt: key, Binding: p.bindings[id]})
	switch result.Outcome {
	case e.Rejected:
		n.Phase = Failed
	case e.Accepted:
		n.Phase = Active
		a.Observation = e.Observation{State: e.Queued, Ref: result.Ref}
	default:
		n.Phase = Review
		a.Observation = e.Observation{State: e.Uncertain, Ref: result.Ref}
	}
	return nil
}

func (p Plan) Observe(r *Run, id string, queried e.Reference, next e.Observation, out Inputs) error {
	if !p.matches(r) {
		return ErrInvalid
	}
	n := r.Nodes[id]
	a := n.Current()
	if a == nil || n.Phase != Active && n.Phase != Review {
		return ErrConflict
	}
	b := p.bindings[id]
	if !next.Ref.Matches(e.Request{Attempt: a.ID, Binding: b}) {
		return e.ErrReference
	}
	merged, err := e.Merge(a.Observation, queried, next)
	if err != nil {
		return err
	}
	switch merged.State {
	case e.Succeeded:
		if err = b.Definition.Outputs.ValidateValues(out.Values, out.Pins); err != nil {
			return err
		}
		if b.Definition.Category == c.Build {
			for _, pin := range out.Pins {
				if pin.Source.Kind != artifact.CI || pin.Source.ID != a.ID || pin.Output != pin.Input || pin.Source.Revision == "" {
					return ErrInvalid
				}
			}
		}
		n.Phase = Success
		a.Outputs = out.Clone()
	case e.Failed:
		n.Phase = Failed
	case e.Cancelled:
		n.Phase = Cancelled
	case e.Uncertain:
		n.Phase = Review
	default:
		n.Phase = Active
	}
	a.Observation = merged
	return nil
}
