package workflow

import "testing"

func TestDependencies(t *testing.T) {
	w := flow("build", "wait", "deploy")
	n := &w.Nodes[2]
	n.After = []string{"wait"}
	n.Wires = []Wire{{"build", "ok", "flag"}}
	b := bindings(w)
	g, err := w.dependencies(b)
	if err != nil || len(g["deploy"]) != 2 {
		t.Fatal(g, err)
	}
	for _, wire := range []Wire{{"missing", "ok", "flag"}, {"build", "other", "flag"}, {"build", "ok", "other"}} {
		n.Wires[0] = wire
		if _, err = w.dependencies(b); err == nil {
			t.Fatal(wire)
		}
	}
	n.Wires[0] = Wire{"build", "ok", "flag"}
	b["build"].Definition.Outputs.Fields[0].Type = "string"
	if _, err = w.dependencies(b); err == nil {
		t.Fatal("wrong type")
	}
	b = bindings(w)
	n.Values = map[string]string{"flag": "true"}
	if _, err = w.dependencies(b); err == nil {
		t.Fatal("overwritten")
	}
	n.Values = nil
	n.Wires = nil
	n.After = []string{"missing"}
	if _, err = w.dependencies(b); err == nil {
		t.Fatal("missing predecessor")
	}
	n.After = nil
	b["deploy"].Definition.Inputs.Fields[0].Optional = false
	if _, err = w.dependencies(b); err == nil {
		t.Fatal("absent required input")
	}
}
