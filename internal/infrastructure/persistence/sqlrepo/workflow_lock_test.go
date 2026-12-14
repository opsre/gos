package sqlrepo

import (
	d "gos/internal/domain/delivery"
	w "gos/internal/domain/workflow"
	"testing"
)

func TestWorkflowLocks(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			s := workflowDB(t, driver, artifactTestDSN(t, driver))
			ctx := t.Context()
			change := func(from, to map[d.Target]string) error {
				tx, err := s.db.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				if err = s.locks(ctx, tx, from, to); err != nil {
					return err
				}
				return tx.Commit()
			}
			target := d.Target{App: "app", Environment: "prod", Resource: "api"}
			a, b := map[d.Target]string{target: "a"}, map[d.Target]string{target: "b"}
			if err := change(nil, a); err != nil {
				t.Fatal(err)
			}
			if err := change(nil, b); err != w.ErrBlocked {
				t.Fatal(err)
			}
			if err := change(b, nil); err != w.ErrConflict {
				t.Fatal(err)
			}
			if err := change(a, nil); err != nil {
				t.Fatal(err)
			}
			if err := change(nil, b); err != nil {
				t.Fatal(err)
			}
		})
	}
}
