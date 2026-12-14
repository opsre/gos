package workflow

import (
	e "gos/internal/domain/execution"
	"testing"
)

func TestEvents(t *testing.T) {
	p := planFor(t, flow("a"))
	r := start(t, p)
	_ = p.Advance(r)
	key, _ := p.Claim(r, "a")
	ref := accept(t, p, r, "a", key)
	ev := Event{ID: "evt", Queried: ref, Observation: e.Observation{Ref: ref, State: e.Failed}}
	if changed, err := p.Apply(r, "a", ev); !changed || err != nil {
		t.Fatal(err)
	}
	if changed, err := p.Apply(r, "a", ev); changed || err != nil {
		t.Fatal("replay")
	}
	ev.Observation.State = e.Running
	if _, err := p.Apply(r, "a", ev); err != ErrConflict {
		t.Fatal("collision")
	}
	ev.ID = "different"
	if _, err := p.Apply(r, "a", ev); err != ErrConflict {
		t.Fatal("regression")
	}
}
