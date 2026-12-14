package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestSkippedProducer(t *testing.T) {
	def := flow("start", "producer", "required", "optional", "after")
	def.Nodes[1].When = &Condition{"start", "ok", "false"}
	def.Nodes[2].Wires = []Wire{{"producer", "ok", "flag"}}
	def.Nodes[3].Wires = []Wire{{"producer", "ok", "flag"}}
	def.Nodes[4].After = []string{"producer"}
	b := bindings(def)
	b["required"].Definition.Inputs.Fields[0].Optional = false
	v, err := Freeze(def, b)
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.Plan()
	if err != nil {
		t.Fatal(err)
	}
	r := start(t, p)
	_ = p.Advance(r)
	complete(t, p, r, "start", e.Succeeded)
	if r.Nodes["required"].Phase != Blocked || r.Nodes["optional"].Phase != Ready || r.Nodes["after"].Phase != Ready {
		t.Fatal("incorrect skipped dependencies")
	}
}
