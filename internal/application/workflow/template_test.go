package workflow

import (
	w "gos/internal/domain/workflow"
	"strings"
	"testing"
)

func TestCompile(t *testing.T) {
	s, u, _ := setup(t, &fakePlatform{})
	ctx := t.Context()
	p, r, err := s.Store.LoadRun(ctx, "app", "run")
	if err != nil {
		t.Fatal(err)
	}
	b := p.Binding("one")
	def := w.Definition{App: "app", Ref: r.Definition, Nodes: []w.Node{{ID: "one", Target: b.Target, Capability: b.Definition.Ref}}}
	v, err := Compile(ctx, s.Center, u, def)
	if err != nil || v.Hash() != r.PlanHash {
		t.Fatal("different preview", err)
	}
	def.Nodes[0].After = []string{"one"}
	if _, err = Compile(ctx, s.Center, u, def); err == nil || !strings.Contains(err.Error(), "one -> one") {
		t.Fatal("cycle", err)
	}
	def.Nodes[0].After = nil
	u.Status = ""
	if _, err = Compile(ctx, s.Center, u, def); err == nil {
		t.Fatal("unauthorized")
	}
}
