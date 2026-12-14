package sqlrepo

import (
	"context"
	"database/sql"

	c "gos/internal/domain/capability"
	w "gos/internal/domain/workflow"
)

func (s *WorkflowStore) Snapshot(ctx context.Context, app string, ref c.Ref) (w.Version, error) {
	var hash, data string
	err := s.db.QueryRowContext(ctx, `SELECT plan_hash,snapshot_json FROM workflow_version WHERE application_id=? AND template_key=? AND revision=?`, app, ref.Key, ref.Version).Scan(&hash, &data)
	if err == sql.ErrNoRows {
		return w.Version{}, w.ErrNotFound
	}
	if err != nil {
		return w.Version{}, err
	}
	v, err := w.Restore(data, hash)
	if err != nil {
		return w.Version{}, err
	}
	def, err := v.Definition()
	if err != nil || def.Ref != ref || def.App != app {
		return w.Version{}, w.ErrInvalid
	}
	return v, nil
}
