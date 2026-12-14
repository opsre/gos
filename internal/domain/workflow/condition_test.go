package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestCondition(t *testing.T) {
	def := flow("source", "yes", "no")
	def.Nodes[1].When = &Condition{"source", "ok", "true"}
	def.Nodes[2].When = &Condition{"source", "ok", "false"}
	p := planFor(t, def)
	r := start(t, p)
	if err := p.Advance(r); err != nil {
		t.Fatal(err)
	}
	complete(t, p, r, "source", e.Succeeded)
	yes, no := r.Nodes["yes"], r.Nodes["no"]
	if yes.Phase != Ready || !yes.Decision.Matched || no.Phase != Skipped || no.Decision.Actual != "true" || no.Decision.Reason != "condition_false" {
		t.Fatal(yes, no)
	}
	for _, bad := range []Condition{{"source", "bad", "true"}, {"bad", "ok", "true"}, {"source", "ok", "1"}} {
		def.Nodes[1].When = &bad
		if _, err := Freeze(def, bindings(def)); err == nil {
			t.Fatal(bad)
		}
	}
}
