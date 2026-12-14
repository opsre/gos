package workflow

import (
	"context"
	"errors"
	"testing"

	ax "gos/internal/application/execution"
	e "gos/internal/domain/execution"
	w "gos/internal/domain/workflow"
)

type interrupted struct {
	Store
	calls int
}

func (s *interrupted) Update(ctx context.Context, app, id string, expected int64, change func(w.Plan, *w.Run) error) (w.Run, error) {
	s.calls++
	if s.calls == 2 {
		return w.Run{}, errors.New("simulated write loss")
	}
	return s.Store.Update(ctx, app, id, expected, change)
}

func TestLostReference(t *testing.T) {
	for _, loss := range []bool{true, false} {
		f := &fakePlatform{unknown: !loss}
		s, u, now := setup(t, f)
		ctx := t.Context()
		store := s.Store
		if loss {
			s.Store = &interrupted{Store: store}
		}
		_, err := s.Dispatch(ctx, u, "app", "run", "one")
		if (err != nil) != loss {
			t.Fatal("fault injection", err)
		}
		s.Store = store
		s.Worker = "replacement"
		*now += 31
		r, err := s.Reconcile(ctx, u, "app", "run", "one", ax.Session{Center: s.Center, Registry: s.Registry})
		if !errors.Is(err, e.ErrReference) || r.Nodes["one"].Phase != w.Review {
			t.Fatal("missing review", err)
		}
		if _, err = s.Dispatch(ctx, u, "app", "run", "one"); err == nil || f.submits.Load() != 1 {
			t.Fatal("resubmitted")
		}
	}
}

func TestConcurrentSubmission(t *testing.T) {
	f := &fakePlatform{}
	s, u, now := setup(t, f)
	ctx := t.Context()
	done := make(chan error, 2)
	for _, worker := range []string{"first", "second"} {
		copy := s
		copy.Worker = worker
		go func() { _, err := copy.Dispatch(ctx, u, "app", "run", "one"); done <- err }()
	}
	a, b := <-done, <-done
	if (a == nil) == (b == nil) || f.submits.Load() != 1 {
		t.Fatal(a, b)
	}
	*now += 31
	s.Worker = "replacement"
	r, err := s.Reconcile(ctx, u, "app", "run", "one", ax.Session{Center: s.Center, Registry: s.Registry})
	if err != nil || r.Nodes["one"].Phase != w.Success || f.queries.Load() != 1 || f.submits.Load() != 1 {
		t.Fatal("reconcile", err)
	}
}
