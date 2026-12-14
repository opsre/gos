package workflow

import (
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	"testing"
)

func flow(ids ...string) Definition {
	w := Definition{App: "app", Ref: c.Ref{Key: "publish", Version: "v2"}}
	for _, id := range ids {
		w.Nodes = append(w.Nodes, Node{ID: id, Target: d.Target{App: "app", Environment: "test", Resource: id}, Capability: c.Ref{Key: "check", Version: "v1"}})
	}
	return w
}
func TestIdentity(t *testing.T) {
	if _, err := flow("a", "a").index(); err == nil {
		t.Fatal("duplicate")
	}
	w := flow("a")
	if _, err := w.index(); err != nil {
		t.Fatal(err)
	}
	w.Nodes[0].Target.App = "other"
	if _, err := w.index(); err == nil {
		t.Fatal("cross application")
	}
	start := Start{App: "app", OrderID: "order", ActorID: "user", RequestKey: "request"}
	if !start.Valid() || (Start{}).Valid() {
		t.Fatal("start")
	}
}
