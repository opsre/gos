package workflow

import (
	"context"
	d "gos/internal/domain/delivery"
	w "gos/internal/domain/workflow"
	"testing"
)

type testJournal struct {
	result d.Result
	count  int
}

func (j *testJournal) ClaimNotice(context.Context, d.Notice) (d.Result, bool, error) {
	if j.result != "" {
		return j.result, false, nil
	}
	j.result = d.Sending
	return j.result, true, nil
}
func (j *testJournal) FinishNotice(_ context.Context, _ d.Notice, r d.Result) error {
	j.result = r
	return nil
}
func (j *testJournal) Send(context.Context, d.Notice) (d.Result, error) {
	j.count++
	return "", context.DeadlineExceeded
}
func TestNotice(t *testing.T) {
	s, _, _ := setup(t, &fakePlatform{})
	ctx := t.Context()
	r, err := s.Store.Update(ctx, "app", "run", 1, func(p w.Plan, r *w.Run) error { return r.Cancel() })
	if err != nil || len(r.Notices) != 1 {
		t.Fatal("missing event", err)
	}
	j := &testJournal{}
	for id := range r.Notices {
		for range 2 {
			state, err := s.Notify(ctx, "app", "run", id, "channel", j, j)
			if err != nil || state != d.Unconfirmed {
				t.Fatal(state, err)
			}
		}
	}
	if j.count != 1 {
		t.Fatal("duplicate delivery")
	}
}
