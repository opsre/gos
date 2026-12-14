package workflow

import (
	"reflect"
	"testing"
)

func planFor(t *testing.T, def Definition) Plan {
	t.Helper()
	v, err := Freeze(def, bindings(def))
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.Plan()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlan(t *testing.T) {
	def := flow("end", "b", "a")
	def.Nodes[0].After = []string{"b", "a"}
	p := planFor(t, def)
	steps := p.Steps()
	if steps[0].ID != "a" || steps[1].ID != "b" || steps[2].ID != "end" {
		t.Fatal(steps)
	}
	steps[2].Requires[0] = "bad"
	p.Binding("a").Mapping[0].Native = "edited"
	if !reflect.DeepEqual(p.Steps(), planFor(t, def).Steps()) {
		t.Fatal("not deterministic")
	}
	def.Nodes[1].After = []string{"end"}
	if _, err := Freeze(def, bindings(def)); err == nil {
		t.Fatal("cycle accepted")
	}
}
