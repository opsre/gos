package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestManualReview(t *testing.T) {
	p := planFor(t, flow("a"))
	r := start(t, p)
	_ = p.Advance(r)
	_, _ = p.Acquire(r, "a", "worker", 100, 10)
	a := r.Nodes["a"].Current()
	_ = p.Submitted(r, "a", a.ID, e.Submission{Outcome: e.Unknown})
	ref := (e.Request{Attempt: a.ID, Binding: p.Binding("a")}).Reference("external", "")
	proof := ReviewRecord{Actor: "operator", At: 111, Reference: ref}
	if p.Attach(r, "a", proof) == nil {
		t.Fatal("missing proof")
	}
	proof.Evidence = "ticket"
	proof.Reference.Attempt = "wrong"
	if p.Attach(r, "a", proof) == nil {
		t.Fatal("wrong attempt")
	}
	proof.Reference = ref
	if err := p.Attach(r, "a", proof); err != nil {
		t.Fatal(err)
	}
	if len(a.Reviews) != 1 || a.Reviews[0] != proof || r.Nodes["a"].Phase != Review {
		t.Fatal("false success")
	}
	if err := p.Observe(r, "a", ref, e.Observation{Ref: ref, State: e.Failed}, Inputs{}); err != nil {
		t.Fatal(err)
	}
}
