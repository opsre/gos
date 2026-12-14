package sqlrepo

import (
	"context"
	"database/sql"

	d "gos/internal/domain/delivery"
	w "gos/internal/domain/workflow"
)

func (s *WorkflowStore) locks(ctx context.Context, tx *sql.Tx, before, after map[d.Target]string) error {
	for target, id := range before {
		if after[target] == id {
			continue
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM workflow_lock WHERE application_id=? AND environment_id=? AND resource_id=? AND attempt_id=?`, target.App, target.Environment, target.Resource, id)
		if err != nil {
			return err
		}
		if count, err := res.RowsAffected(); err != nil || count != 1 {
			return w.ErrConflict
		}
	}
	for target, id := range after {
		if before[target] == id {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO workflow_lock(application_id,environment_id,resource_id,attempt_id) VALUES (?,?,?,?)`, target.App, target.Environment, target.Resource, id)
		if err != nil {
			if isDuplicateKeyError(s.driver, err) {
				return w.ErrBlocked
			}
			return err
		}
	}
	return nil
}
