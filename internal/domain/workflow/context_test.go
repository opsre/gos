package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestScopedValues(t *testing.T) {
	def := flow("a", "b", "c")
	for i := 1; i < 3; i++ {
		def.Nodes[i].Wires = []Wire{{"a", "ok", "flag"}}
	}
	p := planFor(t, def)
	r := start(t, p)
	if err := p.Advance(r); err != nil {
		t.Fatal(err)
	}
	complete(t, p, r, "a", e.Succeeded)
	if _, err := p.Claim(r, "b"); err != nil {
		t.Fatal(err)
	}
	r.Nodes["b"].Current().Inputs.Values["flag"] = "changed"
	in, err := p.Resolve(r, "c")
	if err != nil || in.Values["flag"] != "true" {
		t.Fatal(in, err)
	}
	r.Nodes["a"].Current().Outputs.Values["ok"] = "bad"
	if _, err = p.Claim(r, "c"); err == nil || r.Nodes["c"].Current() != nil {
		t.Fatal("invalid value passed")
	}
}
