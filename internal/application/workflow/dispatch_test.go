package workflow

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	ac "gos/internal/application/capability"
	ax "gos/internal/application/execution"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
	w "gos/internal/domain/workflow"
	"gos/internal/infrastructure/persistence/sqlrepo"
	_ "modernc.org/sqlite"
)

type fakePlatform struct {
	submits, checks, queries atomic.Int32
	revokeAt                 int32
	invalid, unknown         bool
	logs                     bool
}

func (*fakePlatform) Authorize(context.Context, string, ac.Action, ac.Scope) error { return nil }
func (f *fakePlatform) Check(_ context.Context, _ user.User, i Intent) (Decision, error) {
	if f.checks.Add(1) == f.revokeAt {
		return Decision{}, w.ErrBlocked
	}
	decision := Decision{Policy: "policy", Required: true, ApprovedBy: "approver", Fingerprint: i.Fingerprint("policy")}
	if f.invalid {
		decision.Fingerprint = "other"
	}
	return decision, nil
}
func (f *fakePlatform) Features() e.Features { return e.Features{Observe: true, Logs: f.logs} }
func (f *fakePlatform) Submit(_ context.Context, r e.Request) e.Submission {
	f.submits.Add(1)
	if f.unknown {
		return e.Submission{Outcome: e.Unknown}
	}
	return e.Submission{Outcome: e.Accepted, Ref: r.Reference("job", "")}
}
func (f *fakePlatform) Observe(_ context.Context, ref e.Reference) (e.Observation, error) {
	f.queries.Add(1)
	return e.Observation{Ref: ref, State: e.Succeeded}, nil
}

func setup(t *testing.T, f *fakePlatform) (Scheduler, user.User, *int64) {
	t.Helper()
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "run.sqlite")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := sqlrepo.NewWorkflowStore(db, "sqlite")
	if err = store.InitSchema(ctx); err != nil {
		t.Fatal(err)
	}
	ref := c.Ref{Key: "check", Version: "v1"}
	target := d.Target{App: "app", Environment: "test", Resource: "api"}
	cat := &c.Catalog{}
	if err = cat.Publish(c.Definition{Ref: ref, Category: c.Check, Title: "check"}); err != nil {
		t.Fatal(err)
	}
	b, err := cat.Bind(target, c.Implementation{Ref: ref, Contract: ref, Adapter: "fake", Operation: "check"}, c.Instance{Ref: ref, Adapter: "fake", CredentialRef: "vault-ref"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := &ax.Registry{}
	if err = registry.Register(b.Instance, "fake", f); err != nil {
		t.Fatal(err)
	}
	def := w.Definition{App: "app", Ref: ref, Nodes: []w.Node{{ID: "one", Target: target, Capability: ref}}}
	v, err := w.Freeze(def, map[string]c.Binding{"one": b})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Publish(ctx, v); err != nil {
		t.Fatal(err)
	}
	if _, err = store.CreateRun(ctx, v, "run", w.Start{App: "app", ActorID: "owner", OrderID: "order", RequestKey: "key"}); err != nil {
		t.Fatal(err)
	}
	now := int64(1000)
	rt := Runtime{Store: store, Worker: "worker", Clock: func() time.Time { return time.Unix(now, 0) }}
	return Scheduler{Runtime: rt, Center: ac.Center{Catalog: cat, Policy: f}, Registry: registry, Admission: f}, user.User{ID: "owner", Status: user.StatusActive}, &now
}

func TestAdmission(t *testing.T) {
	for _, f := range []*fakePlatform{{invalid: true}, {revokeAt: 1}, {revokeAt: 2}, {}} {
		s, u, _ := setup(t, f)
		_, err := s.Dispatch(t.Context(), u, "app", "run", "one")
		if f.invalid || f.revokeAt != 0 {
			if err == nil || f.submits.Load() != 0 {
				t.Fatal("unauthorized submission", err)
			}
		} else if err != nil || f.submits.Load() != 1 {
			t.Fatal(err)
		}
	}
}
