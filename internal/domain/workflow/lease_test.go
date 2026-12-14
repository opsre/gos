package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestTakeover(t *testing.T) {
	p := planFor(t, flow("a"))
	r := start(t, p)
	_ = p.Advance(r)
	first, err := p.Acquire(r, "a", "worker", 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Acquire(r, "a", "other", 14, 5); err != ErrBlocked {
		t.Fatal(err)
	}
	second, err := p.Acquire(r, "a", "other", 15, 5)
	n := r.Nodes["a"]
	a := n.Current()
	if err != nil || n.Phase != Review || len(n.Attempts) != 1 || a.OwnedBy(first, 15) || !a.OwnedBy(second, 15) || second.Epoch != 2 {
		t.Fatal("unsafe takeover", err)
	}
	if err = p.Submitted(r, "a", a.ID, e.Submission{Outcome: e.Rejected}); err != ErrConflict {
		t.Fatal("stale worker")
	}
}
