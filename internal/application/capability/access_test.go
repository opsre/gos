package capability

import (
	"context"
	"encoding/json"
	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"strings"
	"testing"
)

type grant struct {
	scope  Scope
	action Action
}

func (g *grant) Authorize(_ context.Context, id string, a Action, s Scope) error {
	if g.scope != s || id != "operator" || g.action != a {
		return c.ErrDenied
	}
	return nil
}
func TestRecheck(t *testing.T) {
	ctx := t.Context()
	def := c.Definition{Ref: c.Ref{Key: "deploy", Version: "v1"}, Category: c.Deploy, Title: "部署", Inputs: c.Schema{Artifacts: []d.Input{{Name: "app", Kind: artifact.Image}}}}
	target := d.Target{App: "shop", Environment: "prod", Resource: "svc"}
	inst := c.Instance{Ref: c.Ref{Key: "primary", Version: "v1"}, Adapter: "sync", CredentialRef: "private-ref"}
	impl := c.Implementation{Ref: c.Ref{Key: "sync", Version: "v1"}, Contract: def.Ref, Adapter: "sync", Operation: "update"}
	actor := user.User{ID: "operator", Status: user.StatusActive}
	g := &grant{Scope{target, def.Ref, impl.Ref, inst.Ref, inst.CredentialRef}, Use}
	m := Center{Catalog: &c.Catalog{}, Policy: g}
	if err := m.Catalog.Publish(def); err != nil {
		t.Fatal(err)
	}
	mapping := []c.Mapping{{Key: "app", Native: "APP"}}
	b, err := m.Catalog.Bind(target, impl, inst, mapping)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	if strings.Contains(string(raw), inst.CredentialRef) {
		t.Fatal("leaked")
	}
	if err := m.Recheck(ctx, actor, b); err != nil {
		t.Fatal(err)
	}
	a, err := DeploymentRules(b, "conf", "review", "auth")
	if err != nil {
		t.Fatal(err)
	}
	g.action = View
	if m.Recheck(ctx, actor, b) != c.ErrDenied {
		t.Fatal("view allowed use")
	}
	g.action = Use
	inst.Ref.Version = "v2"
	next, err := m.Catalog.Bind(target, impl, inst, mapping)
	if err != nil {
		t.Fatal(err)
	}
	if m.Recheck(ctx, actor, b) != c.ErrDenied {
		t.Fatal("unauthorized instance")
	}
	g.scope.Instance = inst.Ref
	if m.Recheck(ctx, actor, b) != c.ErrConflict {
		t.Fatal("rebound")
	}
	current, _ := DeploymentRules(next, "conf", "review", "auth")
	if (d.Snapshot{Rules: a}).Fingerprint("order") == (d.Snapshot{Rules: current}).Fingerprint("order") {
		t.Fatal("approval transferred")
	}
	g.scope.CredentialRef = "other"
	if m.Recheck(ctx, actor, next) != c.ErrDenied {
		t.Fatal("wrong grant")
	}
}
