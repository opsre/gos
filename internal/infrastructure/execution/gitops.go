package execution

import (
	"context"

	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
)

// Change is produced by an authorized platform plan, not by native values.
// The approval port must compare the request, exact pins, target, base and
// desired tree with the current approved snapshot before any write.
type Change struct {
	Base     string
	Tree     string
	AutoSync bool
}
type ChangePolicy interface {
	ApprovedChange(context.Context, e.Request) (Change, error)
}
type Git interface {
	Head(ctx context.Context, operation string) (string, error)
	// Commit must atomically compare Base, write only Tree and return its
	// immutable revision. Never rebase, resolve a branch or retry a failed push.
	Commit(ctx context.Context, operation, attempt string, change Change) (string, error)
}
type GitOps struct {
	Policy ChangePolicy
	Repo   Git
	Argo   *Argo
}

func (g *GitOps) Features() e.Features { return e.Features{Observe: true, Reconcile: true} }
func (g *GitOps) Submit(ctx context.Context, req e.Request) e.Submission {
	refused := e.Submission{Outcome: e.Rejected}
	if g.Repo == nil || g.Policy == nil || g.Argo == nil || g.Argo.API == nil || req.Binding.Instance.Adapter != "gitops" || !d.ValidID(req.Attempt) {
		return refused
	}
	op := req.Binding.Implementation.Operation
	app := g.Argo.Applications[op]
	if !d.ValidID(app) {
		return refused
	}
	change, err := g.Policy.ApprovedChange(ctx, req)
	if err != nil || !revision.MatchString(change.Base) || !revision.MatchString(change.Tree) {
		return refused
	}
	head, err := g.Repo.Head(ctx, op)
	if err != nil || head != change.Base || ctx.Err() != nil {
		return refused
	}
	sha, err := g.Repo.Commit(ctx, op, req.Attempt, change)
	if err != nil || !revision.MatchString(sha) {
		return e.Submission{Outcome: e.Unknown}
	}
	ref := req.Reference(app, sha)
	if change.AutoSync {
		return e.Submission{Outcome: e.Accepted, Ref: ref}
	}
	// Git was already mutated. An ambiguous sync is not a rejected deployment.
	sub := g.Argo.sync(ctx, ref)
	if sub.Outcome != e.Accepted {
		return e.Submission{Outcome: e.Unknown, Ref: ref}
	}
	return sub
}
func (g *GitOps) Observe(ctx context.Context, r e.Reference) (e.Observation, error) {
	return g.Argo.Observe(ctx, r)
}
func (g *GitOps) Reconcile(ctx context.Context, r e.Reference) (e.Observation, error) {
	return g.Observe(ctx, r)
}
