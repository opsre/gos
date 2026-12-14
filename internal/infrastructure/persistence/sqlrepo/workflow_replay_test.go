package sqlrepo

import (
	w "gos/internal/domain/workflow"
	"testing"
)

func TestWorkflowReplay(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			ctx := t.Context()
			s := workflowDB(t, driver, artifactTestDSN(t, driver))
			v := testWorkflow(t, "v1")
			if err := s.Publish(ctx, v); err != nil {
				t.Fatal(err)
			}
			start := w.Start{App: "demo", ActorID: "actor", OrderID: "order", RequestKey: "key"}
			if _, err := s.CreateRun(ctx, v, "run", start); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Update(ctx, "demo", "run", 1, claimOne); err != nil {
				t.Fatal(err)
			}
			got, err := s.CreateRun(ctx, v, "another", start)
			if err != nil || got.ID != "run" || got.Version != 2 || len(got.Nodes["one"].Attempts) != 1 {
				t.Fatal("trigger replay", err)
			}
			start.OrderID = "changed"
			if _, err = s.CreateRun(ctx, v, "another", start); err != w.ErrConflict {
				t.Fatal("changed intent")
			}
		})
	}
}
