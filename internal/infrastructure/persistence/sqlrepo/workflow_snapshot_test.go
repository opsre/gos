package sqlrepo

import (
	w "gos/internal/domain/workflow"
	"testing"
)

func TestWorkflowReopen(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			dsn := artifactTestDSN(t, driver)
			s := workflowDB(t, driver, dsn)
			v := testWorkflow(t, "v1")
			ctx := t.Context()
			if err := s.Publish(ctx, v); err != nil {
				t.Fatal(err)
			}
			if err := s.db.Close(); err != nil {
				t.Fatal(err)
			}
			s = workflowDB(t, driver, dsn)
			def, _ := v.Definition()
			got, err := s.Snapshot(ctx, def.App, def.Ref)
			if err != nil || got != v {
				t.Fatal("snapshot lost", err)
			}
			if _, err = s.Snapshot(ctx, "other", def.Ref); err != w.ErrNotFound {
				t.Fatal(err)
			}
			other := testWorkflow(t, "v2")
			if _, err = s.db.ExecContext(ctx, "UPDATE workflow_version SET plan_hash=?, snapshot_json=?", other.Hash(), other.Storage()); err != nil {
				t.Fatal(err)
			}
			if _, err = s.Snapshot(ctx, def.App, def.Ref); err != w.ErrInvalid {
				t.Fatal("substitution", err)
			}
		})
	}
}
