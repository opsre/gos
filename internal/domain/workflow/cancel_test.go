package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestCancel(t *testing.T) {
	def := flow("a", "b", "c")
	def.Nodes[0].Failure.Retries = 1
	def.Nodes[2].After = []string{"a"}
	p := planFor(t, def)
	for _, state := range []e.State{e.Failed, e.Cancelled, e.Succeeded} {
		r := start(t, p)
		_ = p.Advance(r)
		key, _ := p.Claim(r, "a")
		ref := accept(t, p, r, "a", key)
		if r.Cancel() != nil || r.Finished() || r.Nodes["a"].Phase != Active || len(p.Candidates(r)) != 0 {
			t.Fatal("false cancellation")
		}
		next := e.Observation{Ref: ref, State: state}
		var err error
		if state == e.Failed {
			err = p.ObserveFailure(r, "a", ref, next, true)
		} else {
			err = p.Observe(r, "a", ref, next, Inputs{Values: map[string]string{"ok": "true"}})
		}
		if err != nil || !r.Finished() || r.Nodes["a"].Current().Observation.State != state || r.Nodes["c"].Phase != Cancelled {
			t.Fatal(err)
		}
	}
}
