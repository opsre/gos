package workflow

import (
	"strings"
	"testing"
)

func TestCycle(t *testing.T) {
	w := flow("b", "a")
	w.Nodes[1].After = []string{"b"}
	w.Nodes[0].Wires = []Wire{{"a", "ok", "flag"}}
	g, err := w.dependencies(bindings(w))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.order(); err == nil || !strings.Contains(err.Error(), "a -> b -> a") {
		t.Fatal(err)
	}
	if _, err = (Graph{"a": {"a"}}).order(); err == nil {
		t.Fatal("self cycle")
	}
}
