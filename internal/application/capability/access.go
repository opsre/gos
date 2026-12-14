// Package capability authorizes a versioned capability binding for a target.
package capability

import (
	"context"
	"slices"

	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
)

type Action string

const (
	View Action = "capability.view"
	Use  Action = "capability.use"
)

type Scope struct {
	Target         d.Target
	Contract       c.Ref
	Implementation c.Ref
	Instance       c.Ref
	CredentialRef  string `json:"-"`
}

// Authorize must validate all dimensions including live account status.
// A credential reference conveys no permission to retrieve the secret.
type Policy interface {
	Authorize(ctx context.Context, actorID string, action Action, scope Scope) error
}

type Center struct {
	Catalog *c.Catalog
	Policy  Policy
}

func (m Center) Resolve(ctx context.Context, u user.User, a Action, t d.Target, ref c.Ref) (c.Binding, error) {
	if m.Catalog == nil || m.Policy == nil || !d.ValidID(u.ID) || u.Status != user.StatusActive || !t.Valid() || !ref.Valid() || a != Use && a != View {
		return c.Binding{}, c.ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return c.Binding{}, err
	}
	b, err := m.Catalog.Resolve(t, ref)
	if err != nil {
		return c.Binding{}, c.ErrUnavailable
	}
	if err := m.AuthorizeBound(ctx, u, a, b); err != nil {
		return c.Binding{}, err
	}
	return b, nil
}

// AuthorizeBound is for an already persisted attempt. Rebinding the next
// run must not redirect in-flight queries to a different native instance.
func (m Center) AuthorizeBound(ctx context.Context, u user.User, a Action, b c.Binding) error {
	if m.Policy == nil || !d.ValidID(u.ID) || u.Status != user.StatusActive || b.Validate() != nil || a != Use && a != View {
		return c.ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	scope := Scope{Target: b.Target, Contract: b.Definition.Ref, Implementation: b.Implementation.Ref, Instance: b.Instance.Ref, CredentialRef: b.Instance.CredentialRef}
	if err := m.Policy.Authorize(ctx, u.ID, a, scope); err != nil {
		return c.ErrDenied
	}
	return nil
}

// DeploymentRules is a trusted P2 policy projection. Resolve(Use) is also
// required at execution; reading this definition never grants permission.
func DeploymentRules(b c.Binding, config, approval, permission string) (d.Rules, error) {
	if b.Validate() != nil || b.Definition.Category != c.Deploy {
		return d.Rules{}, c.ErrInvalid
	}
	r := d.Rules{Target: b.Target, Config: config, Capability: b.Definition.Ref.String(), Implementation: b.Revision(), ApprovalPolicy: approval, PermissionPolicy: permission, Inputs: slices.Clone(b.Definition.Inputs.Artifacts)}
	if !r.Valid(b.Target) {
		return d.Rules{}, c.ErrInvalid
	}
	return r, nil
}

func (m Center) Recheck(ctx context.Context, u user.User, frozen c.Binding) error {
	live, err := m.Resolve(ctx, u, Use, frozen.Target, frozen.Definition.Ref)
	if err != nil {
		return err
	}
	if frozen.Revision() != live.Revision() {
		return c.ErrConflict
	}
	return nil
}
