package sqlrepo

import (
	"context"
	"database/sql"
	"encoding/json"

	d "gos/internal/domain/delivery"
)

// Allocate a monotonic generation per target in the same transaction as the
// submit claim. Never order deployments by callbacks or wall-clock timestamps.
func (r *DeliveryStore) recordIntent(ctx context.Context, tx *sql.Tx, o d.Order) error {
	t := o.Request.Target
	args := []any{t.App, t.Environment, t.Resource}
	stmt := `INSERT INTO delivery_target(application_id,environment_id,resource_id,generation) VALUES(?,?,?,1)`
	if r.driver == "mysql" {
		stmt += " ON DUPLICATE KEY UPDATE generation=generation+1"
	} else {
		stmt += " ON CONFLICT(application_id,environment_id,resource_id) DO UPDATE SET generation=generation+1"
	}
	if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
		return err
	}
	var generation int64
	if err := tx.QueryRowContext(ctx, `SELECT generation FROM delivery_target WHERE application_id=? AND environment_id=? AND resource_id=?`, args...).Scan(&generation); err != nil {
		return err
	}
	if generation > 1 {
		var state d.State
		if err := tx.QueryRowContext(ctx, `SELECT o.state`+historyJoin+` AND h.generation=?`, t.App, t.Environment, t.Resource, generation-1).Scan(&state); err != nil {
			return err
		}
		if state != d.Succeeded && state != d.Failed {
			return d.ErrConflict
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO delivery_history(application_id,environment_id,resource_id,generation,order_id,deployment_id) VALUES(?,?,?,?,?,?)`, t.App, t.Environment, t.Resource, generation, o.ID, o.Deployment)
	return err
}

const historyJoin = ` FROM delivery_history h JOIN delivery_order o ON h.application_id=o.application_id AND h.order_id=o.id
 WHERE h.application_id=? AND h.environment_id=? AND h.resource_id=?`

func (r *DeliveryStore) History(ctx context.Context, t d.Target, before int64, limit int) ([]d.Deployment, error) {
	if before < 0 || limit < 1 || limit > 100 || !t.Valid() {
		return nil, d.ErrInvalid
	}
	rows, err := r.db.QueryContext(ctx, `SELECT h.generation,o.record_json`+historyJoin+` AND (?=0 OR h.generation<?) ORDER BY h.generation DESC LIMIT ?`, t.App, t.Environment, t.Resource, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []d.Deployment{}
	for rows.Next() {
		var item d.Deployment
		var data []byte
		if err := rows.Scan(&item.Generation, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &item.Order); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Read both versions from a single statement snapshot. The last success is
// selected by generation, not by the date an acknowledgement arrived.
func (r *DeliveryStore) Environment(ctx context.Context, t d.Target) (d.Environment, error) {
	if !t.Valid() {
		return d.Environment{}, d.ErrInvalid
	}
	rows, err := r.db.QueryContext(ctx, `SELECT h.generation,o.record_json`+historyJoin+` AND (
 h.generation=(SELECT generation FROM delivery_target WHERE application_id=? AND environment_id=? AND resource_id=?)
 OR h.generation=(SELECT MAX(h.generation)`+historyJoin+` AND o.state=?)) ORDER BY h.generation DESC`,
		t.App, t.Environment, t.Resource, t.App, t.Environment, t.Resource, t.App, t.Environment, t.Resource, d.Succeeded)
	if err != nil {
		return d.Environment{}, err
	}
	defer rows.Close()
	var env d.Environment
	for rows.Next() {
		var item d.Deployment
		var data []byte
		if err := rows.Scan(&item.Generation, &data); err != nil {
			return d.Environment{}, err
		}
		if err := json.Unmarshal(data, &item.Order); err != nil {
			return d.Environment{}, err
		}
		if env.Desired.Generation == 0 {
			env.Desired = item
		}
		if item.Order.State == d.Succeeded {
			env.LastSuccess = item
		}
	}
	return env, rows.Err()
}
