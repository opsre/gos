package workflow

import (
	"context"

	ac "gos/internal/application/capability"
	c "gos/internal/domain/capability"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
)

// Compile accepts only a v2 graph. Implementations, mappings, instance
// identity and credential references must all come from the live catalog.
func Compile(ctx context.Context, center ac.Center, u user.User, def w.Definition) (w.Version, error) {
	if len(def.Nodes) == 0 || len(def.Nodes) > 256 {
		return w.Version{}, w.ErrInvalid
	}
	bindings := map[string]c.Binding{}
	for _, n := range def.Nodes {
		if n.Target.App != def.App {
			return w.Version{}, w.ErrInvalid
		}
		b, err := center.Resolve(ctx, u, ac.Use, n.Target, n.Capability)
		if err != nil {
			return w.Version{}, err
		}
		bindings[n.ID] = b
	}
	return w.Freeze(def, bindings)
}
