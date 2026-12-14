package workflow

import (
	"testing"

	c "gos/internal/domain/capability"
)

func bindings(w Definition) map[string]c.Binding {
	out := map[string]c.Binding{}
	for _, n := range w.Nodes {
		ref := c.Ref{Key: "local", Version: "v1"}
		flag := c.Field{Key: "ok", Type: c.Boolean}
		out[n.ID] = c.Binding{Target: n.Target, Definition: c.Definition{Ref: n.Capability, Category: c.Check, Title: "check", Inputs: c.Schema{Fields: []c.Field{{Key: "flag", Type: c.Boolean, Optional: true}}}, Outputs: c.Schema{Fields: []c.Field{flag}}}, Implementation: c.Implementation{Ref: ref, Contract: n.Capability, Adapter: "fake", Operation: "check"}, Instance: c.Instance{Ref: ref, Adapter: "fake", CredentialRef: "vault-id"}, Mapping: []c.Mapping{{Key: "flag", Native: "FLAG"}}}
	}
	return out
}
func TestBoundNode(t *testing.T) {
	w := flow("a")
	n, b := w.Nodes[0], bindings(w)["a"]
	if n.validate(b) != nil {
		t.Fatal("valid node")
	}
	for _, change := range []func(*Node){func(n *Node) { n.Capability.Version = "latest" }, func(n *Node) { n.Failure.Retries = -1 }, func(n *Node) { n.Values = map[string]string{"flag": "yes"} }} {
		x := n
		change(&x)
		if x.validate(b) == nil {
			t.Fatal(x)
		}
	}
	b.Definition.Outputs.Fields[0].Type = "bad"
	if n.validate(b) == nil {
		t.Fatal("bad outputs")
	}
}
