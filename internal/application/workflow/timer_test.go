package workflow

import (
	w "gos/internal/domain/workflow"
	"gos/internal/infrastructure/persistence/sqlrepo"
	"testing"
)

func TestTimer(t *testing.T) {
	for _, revoke := range []int32{0, 1} {
		f := &fakePlatform{revokeAt: revoke}
		s, u, now := setup(t, f)
		ctx := t.Context()
		store := s.Store.(*sqlrepo.WorkflowStore)
		_, r, err := store.LoadRun(ctx, "app", "run")
		if err != nil {
			t.Fatal(err)
		}
		v, err := store.Snapshot(ctx, "app", r.Definition)
		if err != nil {
			t.Fatal(err)
		}
		start := w.Start{App: "app", ActorID: u.ID, OrderID: "timer", RequestKey: "scheduled", NotBefore: 1001}
		if _, err = store.CreateRun(ctx, v, "timer", start); err != nil {
			t.Fatal(err)
		}
		tick := func() error { _, err := s.Dispatch(ctx, u, "app", "timer", "one"); return err }
		if tick() == nil || f.checks.Load() != 0 {
			t.Fatal("too early")
		}
		*now = 1001
		if revoke == 1 {
			if tick() == nil || f.submits.Load() != 0 {
				t.Fatal("revoked")
			}
		} else if tick() != nil || tick() == nil || f.submits.Load() != 1 {
			t.Fatal("duplicate timer")
		}
	}
}
