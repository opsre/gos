package workflow

import (
	"context"
	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	w "gos/internal/domain/workflow"
	"testing"
)

func (*fakePlatform) Logs(context.Context, e.Reference, e.Cursor) (e.Page, error) {
	return e.Page{Lines: []string{"safe"}}, nil
}
func TestLogControls(t *testing.T) {
	f := &fakePlatform{}
	s, u, _ := setup(t, f)
	ctx := t.Context()
	r, err := s.Dispatch(ctx, u, "app", "run", "one")
	if err != nil {
		t.Fatal(err)
	}
	a := r.Nodes["one"].Current()
	ref := a.Observation.Ref
	_, err = s.Store.Update(ctx, "app", "run", r.Version, func(p w.Plan, r *w.Run) error {
		return p.Observe(r, "one", ref, e.Observation{Ref: ref, State: e.Running, Steps: []c.Step{{ID: "stage", Name: "test"}}}, w.Inputs{})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, ok := range []bool{false, true} {
		f.logs = ok
		trace, err := s.Trace(ctx, u, orders{}, "app", "order", "run")
		if err != nil {
			t.Fatal(err)
		}
		info := trace.Nodes[0].Attempts[0]
		if len(info.Observation.Steps) != 1 || info.Controls.Cancel || info.Controls.Logs != ok {
			t.Fatal(info)
		}
		page, err := s.Logs(ctx, u, orders{}, "app", "order", "run", "one", a.ID, e.Cursor{})
		if ok && (err != nil || len(page.Lines) != 1) || !ok && err != e.ErrUnsupported {
			t.Fatal(err)
		}
	}
	if _, err = s.Logs(ctx, u, orders{}, "app", "order", "run", "one", a.ID, e.Cursor{Line: 1}); err != e.ErrReference {
		t.Fatal("cursor drift")
	}
}
