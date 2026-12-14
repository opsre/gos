package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func start(t *testing.T, p Plan) *Run {
	t.Helper()
	r, err := p.Start("run", Start{"app", "order", "actor", "request", 0})
	if err != nil {
		t.Fatal(err)
	}
	return &r
}
func accept(t *testing.T, p Plan, r *Run, id, key string) e.Reference {
	t.Helper()
	ref := (e.Request{Attempt: key, Binding: p.Binding(id)}).Reference("external", "")
	if err := p.Submitted(r, id, key, e.Submission{Outcome: e.Accepted, Ref: ref}); err != nil {
		t.Fatal(err)
	}
	return ref
}
func TestMonotone(t *testing.T) {
	p := planFor(t, flow("a"))
	r := start(t, p)
	key := r.begin("a", Inputs{})
	ref := accept(t, p, r, "a", key)
	if p.Submitted(r, "a", key, e.Submission{Outcome: e.Rejected}) != ErrConflict {
		t.Fatal("duplicate")
	}
	if p.Observe(r, "a", ref, e.Observation{Ref: ref, State: e.Failed}, Inputs{}) != nil {
		t.Fatal("fail")
	}
	for _, state := range []e.State{e.Running, e.Succeeded, e.Failed} {
		if p.Observe(r, "a", ref, e.Observation{Ref: ref, State: state}, Inputs{}) != ErrConflict {
			t.Fatal("late event")
		}
	}
	if r.Nodes["a"].Phase != Failed {
		t.Fatal("rollback")
	}
}
