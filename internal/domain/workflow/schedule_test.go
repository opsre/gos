package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func complete(t *testing.T, p Plan, r *Run, id string, state e.State) {
	t.Helper()
	key, err := p.Claim(r, id)
	if err != nil {
		t.Fatal(id, err)
	}
	ref := accept(t, p, r, id, key)
	out := Inputs{Values: map[string]string{"ok": "true"}}
	if err = p.Observe(r, id, ref, e.Observation{Ref: ref, State: state}, out); err != nil {
		t.Fatal(err)
	}
	if err = p.Advance(r); err != nil {
		t.Fatal(err)
	}
}
func TestSerial(t *testing.T) {
	def := flow("a", "b", "c")
	def.Nodes[1].After = []string{"a"}
	def.Nodes[2].After = []string{"b"}
	p := planFor(t, def)
	for _, state := range []e.State{e.Failed, e.Succeeded, e.Cancelled} {
		r := start(t, p)
		if err := p.Advance(r); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Claim(r, "b"); err != ErrBlocked {
			t.Fatal("premature")
		}
		complete(t, p, r, "a", state)
		if state == e.Succeeded {
			complete(t, p, r, "b", state)
			if r.Nodes["c"].Phase != Ready {
				t.Fatal("not ready")
			}
		} else if r.Nodes["c"].Phase != Blocked {
			t.Fatal("failure ignored")
		}
	}
}
