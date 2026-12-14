package workflow

import (
	e "gos/internal/domain/execution"
	w "gos/internal/domain/workflow"
	"testing"
)

func TestCallbackReplay(t *testing.T) {
	f := &fakePlatform{}
	s, u, _ := setup(t, f)
	ctx := t.Context()
	r, err := s.Dispatch(ctx, u, "app", "run", "one")
	if err != nil {
		t.Fatal(err)
	}
	ref := r.Nodes["one"].Current().Observation.Ref
	event := w.Event{ID: "callback", Queried: ref, Observation: e.Observation{Ref: ref, State: e.Succeeded}}
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.Record(ctx, "app", "run", "one", event)
			done <- err
		}()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.Record(ctx, "app", "run", "one", event)
	if err != nil || after.Version != r.Version+1 || len(after.Notices) != 1 || !after.Finished() {
		t.Fatal("duplicate completion", err)
	}
	event.ID = "late"
	event.Observation.State = e.Running
	if _, err = s.Record(ctx, "app", "run", "one", event); err != w.ErrConflict {
		t.Fatal("regression", err)
	}
	if _, err = s.Dispatch(ctx, u, "app", "run", "one"); err == nil || f.submits.Load() != 1 {
		t.Fatal("repeated effect")
	}
}

func TestCrashBeforeSubmit(t *testing.T) {
	f := &fakePlatform{}
	s, u, now := setup(t, f)
	ctx := t.Context()
	r, err := s.Store.Update(ctx, "app", "run", 1, func(p w.Plan, r *w.Run) error {
		_, err := p.Acquire(r, "one", "old", s.now(), 30)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	a := r.Nodes["one"].Current()
	old := s.Runtime
	old.Worker = "old"
	*now += 31
	next, err := s.Reconcile(ctx, u, "app", "run", "one")
	if err != e.ErrReference || next.Nodes["one"].Phase != w.Review {
		t.Fatal("unproven non-submission", err)
	}
	if _, err = old.save(ctx, claim{"app", "run", "one", a.ID, a.Lease}, func(w.Plan, *w.Run) error { return nil }); err != w.ErrBlocked {
		t.Fatal("stale owner")
	}
	if _, err = s.Dispatch(ctx, u, "app", "run", "one"); err == nil || f.submits.Load() != 0 {
		t.Fatal("unsafe submission")
	}
}
