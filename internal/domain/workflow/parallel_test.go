package workflow

import (
	e "gos/internal/domain/execution"
	"slices"
	"testing"
)

func TestFanIn(t *testing.T) {
	def := flow("b", "join", "a")
	def.Nodes[1].After = []string{"a", "b"}
	p := planFor(t, def)
	r := start(t, p)
	if err := p.Advance(r); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Candidates(r), []string{"a", "b"}) {
		t.Fatal("fan out")
	}
	refs := map[string]e.Reference{}
	for _, id := range p.Candidates(r) {
		key, err := p.Claim(r, id)
		if err != nil {
			t.Fatal(err)
		}
		refs[id] = accept(t, p, r, id, key)
	}
	for _, id := range []string{"b", "a"} {
		if len(p.Candidates(r)) != 0 {
			t.Fatal("premature join")
		}
		ref := refs[id]
		if err := p.Observe(r, id, ref, e.Observation{Ref: ref, State: e.Succeeded}, Inputs{Values: map[string]string{"ok": "true"}}); err != nil {
			t.Fatal(err)
		}
		if err := p.Advance(r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Claim(r, "join"); err != nil {
		t.Fatal(err)
	}
	if err := p.Advance(r); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Claim(r, "join"); err != ErrBlocked || len(r.Nodes["join"].Attempts) != 1 {
		t.Fatal("second join")
	}
}
