package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestTimeout(t *testing.T) {
	def := flow("a")
	def.Nodes[0].Failure = FailurePolicy{Retries: 2, TimeoutSeconds: 10}
	p := planFor(t, def)
	r := start(t, p)
	_ = p.Advance(r)
	key, _ := p.claimAt(r, "a", 100)
	ref := accept(t, p, r, "a", key)
	if p.Timeout(r, "a", key, 109) == nil || p.Timeout(r, "a", key, 110) != nil {
		t.Fatal("deadline")
	}
	locks, err := p.Locks(r)
	if err != nil || len(locks) != 1 || r.Nodes["a"].Phase != Review || len(p.Candidates(r)) > 0 {
		t.Fatal("timeout released lock")
	}
	if err = p.Observe(r, "a", ref, e.Observation{Ref: ref, State: e.Cancelled}, Inputs{}); err != nil {
		t.Fatal(err)
	}
}
