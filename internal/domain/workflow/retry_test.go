package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestRetry(t *testing.T) {
	def := flow("a")
	def.Nodes[0].Failure.Retries = 1
	p := planFor(t, def)
	for _, retry := range []bool{false, true} {
		r := start(t, p)
		if err := p.Advance(r); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			key, err := p.Claim(r, "a")
			if err != nil {
				t.Fatal(err)
			}
			ref := accept(t, p, r, "a", key)
			if err = p.ObserveFailure(r, "a", ref, e.Observation{Ref: ref, State: e.Failed}, retry); err != nil {
				t.Fatal(err)
			}
			if !retry {
				break
			}
		}
		n := r.Nodes["a"]
		if n.Phase != Failed || retry && (len(n.Attempts) != 2 || n.Attempts[0].ID == n.Attempts[1].ID) {
			t.Fatal("retry budget")
		}
	}
	r := start(t, p)
	_ = p.Advance(r)
	key, _ := p.Claim(r, "a")
	if err := p.Submitted(r, "a", key, e.Submission{Outcome: e.Unknown}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Claim(r, "a"); err != ErrBlocked {
		t.Fatal("unknown retry")
	}
}
