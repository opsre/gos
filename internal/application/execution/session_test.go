package execution

import (
	"context"
	"testing"

	ac "gos/internal/application/capability"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
)

type policy struct{ deny bool }

func (p *policy) Authorize(context.Context, string, ac.Action, ac.Scope) error {
	if p.deny {
		return c.ErrDenied
	}
	return nil
}

type stub struct{ count int }

func (x *stub) Features() e.Features { return e.Features{} }
func (x *stub) Submit(_ context.Context, r e.Request) e.Submission {
	x.count++
	return e.Submission{Outcome: e.Accepted, Ref: r.Reference("abc", "")}
}
func (x *stub) Observe(context.Context, e.Reference) (e.Observation, error) { panic("unsupported") }

func testSession(t *testing.T, x e.Executor, adapter string) (Session, user.User) {
	t.Helper()
	def := c.Definition{Ref: c.Ref{Key: "build", Version: "v1"}, Category: c.Build, Title: "Build"}
	impl := c.Implementation{Contract: def.Ref, Ref: c.Ref{Key: "native", Version: "v1"}, Adapter: adapter, Operation: "op"}
	in := c.Instance{Ref: c.Ref{Key: "server", Version: "v1"}, Adapter: adapter, CredentialRef: "ref"}
	cat := &c.Catalog{}
	if err := cat.Publish(def); err != nil {
		t.Fatal(err)
	}
	target := d.Target{App: "shop", Environment: "dev", Resource: "server"}
	b, err := cat.Bind(target, impl, in, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := Session{Center: ac.Center{Catalog: cat, Policy: &policy{}}, Registry: &Registry{}, Binding: b, Attempt: "attempt"}
	if err := s.Registry.Register(in, adapter, x); err != nil {
		t.Fatal(err)
	}
	return s, user.User{ID: "operator", Status: user.StatusActive}
}
func TestUnsupported(t *testing.T) {
	ctx := t.Context()
	x := &stub{}
	s, u := testSession(t, x, "fake")
	res, err := s.Submit(ctx, u, nil, nil)
	if err != nil || res.Outcome != e.Accepted {
		t.Fatal(err)
	}
	if _, err := s.Observe(ctx, u, res.Ref); err != e.ErrUnsupported {
		t.Fatal(err)
	}
	if err := s.Cancel(ctx, u, res.Ref); err != e.ErrUnsupported {
		t.Fatal(err)
	}
	if _, err := s.Reconcile(ctx, u, res.Ref); err != e.ErrUnsupported {
		t.Fatal(err)
	}
	if _, err := s.Logs(ctx, u, res.Ref, e.Cursor{}); err != e.ErrUnsupported {
		t.Fatal(err)
	}
	s.Center.Policy.(*policy).deny = true
	if _, err := s.Submit(ctx, u, nil, nil); err != c.ErrDenied || x.count != 1 {
		t.Fatal(err)
	}
}
