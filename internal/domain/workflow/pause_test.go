package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestPause(t *testing.T) {
	def := flow("a", "b")
	def.Nodes[1].After = []string{"a"}
	p := planFor(t, def)
	r := start(t, p)
	_ = p.Advance(r)
	key, _ := p.Claim(r, "a")
	ref := accept(t, p, r, "a", key)
	if r.SetPaused(true) != nil {
		t.Fatal("pause")
	}
	if err := p.Observe(r, "a", ref, e.Observation{Ref: ref, State: e.Succeeded}, Inputs{Values: map[string]string{"ok": "true"}}); err != nil {
		t.Fatal(err)
	}
	_ = p.Advance(r)
	if _, err := p.Claim(r, "b"); err == nil || len(p.Candidates(r)) != 0 {
		t.Fatal("paused claim")
	}
	if r.SetPaused(false) != nil {
		t.Fatal("resume")
	}
	complete(t, p, r, "b", e.Succeeded)
	if !r.Finished() || len(r.Nodes["a"].Attempts) != 1 {
		t.Fatal("replayed")
	}
}
