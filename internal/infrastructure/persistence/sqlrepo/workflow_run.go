package sqlrepo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"

	w "gos/internal/domain/workflow"
)

func recordWorkflow(r w.Run) (string, string, error) {
	data, err := json.Marshal(r)
	if err != nil || len(data) > 12<<20 {
		return "", "", w.ErrInvalid
	}
	return string(data), fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func (s *WorkflowStore) CreateRun(ctx context.Context, v w.Version, id string, start w.Start) (w.Run, error) {
	p, err := v.Plan()
	if err != nil {
		return w.Run{}, err
	}
	r, err := p.Start(id, start)
	if err != nil {
		return w.Run{}, err
	}
	if err = p.Advance(&r); err != nil {
		return w.Run{}, err
	}
	data, hash, err := recordWorkflow(r)
	if err != nil {
		return w.Run{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO workflow_run(application_id,run_id,actor_id,request_key,order_id,plan_hash,version,record_hash,record_json) VALUES(?,?,?,?,?,?,?,?,?)`, start.App, id, start.ActorID, start.RequestKey, start.OrderID, v.Hash(), r.Version, hash, data)
	if err != nil {
		if isDuplicateKeyError(s.driver, err) {
			var priorID string
			err = s.db.QueryRowContext(ctx, "SELECT run_id FROM workflow_run WHERE application_id=? AND actor_id=? AND request_key=?", start.App, start.ActorID, start.RequestKey).Scan(&priorID)
			if err == sql.ErrNoRows {
				return w.Run{}, w.ErrConflict
			}
			if err != nil {
				return w.Run{}, err
			}
			_, prior, err := s.LoadRun(ctx, start.App, priorID)
			if err != nil {
				return w.Run{}, err
			}
			if prior.Start != start || prior.PlanHash != v.Hash() {
				return w.Run{}, w.ErrConflict
			}
			return prior, nil
		}
		return w.Run{}, err
	}
	return r, nil
}

func (s *WorkflowStore) LoadRun(ctx context.Context, app, id string) (w.Plan, w.Run, error) {
	var data, hash, planHash string
	var r w.Run
	var start w.Start
	start.App = app
	var version int64
	err := s.db.QueryRowContext(ctx, `SELECT actor_id,request_key,order_id,plan_hash,version,record_hash,record_json FROM workflow_run WHERE application_id=? AND run_id=?`, app, id).Scan(&start.ActorID, &start.RequestKey, &start.OrderID, &planHash, &version, &hash, &data)
	if err == sql.ErrNoRows {
		return w.Plan{}, w.Run{}, w.ErrNotFound
	}
	if err != nil {
		return w.Plan{}, w.Run{}, err
	}
	if fmt.Sprintf("%x", sha256.Sum256([]byte(data))) != hash || json.Unmarshal([]byte(data), &r) != nil {
		return w.Plan{}, w.Run{}, w.ErrInvalid
	}
	start.NotBefore = r.Start.NotBefore
	if !start.Valid() || r.Start != start || r.ID != id || r.PlanHash != planHash || r.Version != version {
		return w.Plan{}, w.Run{}, w.ErrInvalid
	}
	v, err := s.Snapshot(ctx, app, r.Definition)
	if err != nil {
		return w.Plan{}, w.Run{}, err
	}
	if v.Hash() != planHash {
		return w.Plan{}, w.Run{}, w.ErrInvalid
	}
	p, err := v.Plan()
	if err != nil {
		return w.Plan{}, w.Run{}, err
	}
	if _, err = p.Locks(&r); err != nil {
		return w.Plan{}, w.Run{}, err
	}
	return p, r, nil
}

// Update applies a pure transition to a detached run. A stale worker loses
// the version race; neither its locks nor its computed successors survive.
// Never perform external calls inside change: success is only known at Commit.
func (s *WorkflowStore) Update(ctx context.Context, app, id string, expected int64, change func(w.Plan, *w.Run) error) (w.Run, error) {
	p, r, err := s.LoadRun(ctx, app, id)
	if err != nil {
		return w.Run{}, err
	}
	if r.Version != expected {
		return w.Run{}, w.ErrConflict
	}
	start := r.Start
	before, err := p.Locks(&r)
	if err != nil {
		return w.Run{}, err
	}
	if err = change(p, &r); err != nil {
		return w.Run{}, err
	}
	if r.Start != start || r.ID != id || r.Version != expected {
		return w.Run{}, w.ErrInvalid
	}
	if err = p.Advance(&r); err != nil {
		return w.Run{}, err
	}
	after, err := p.Locks(&r)
	if err != nil {
		return w.Run{}, err
	}
	r.Version++
	data, hash, err := recordWorkflow(r)
	if err != nil {
		return w.Run{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return w.Run{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE workflow_run SET version=?,record_hash=?,record_json=? WHERE application_id=? AND run_id=? AND version=? AND plan_hash=?`, r.Version, hash, data, app, id, expected, r.PlanHash)
	if err != nil {
		return w.Run{}, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return w.Run{}, w.ErrConflict
	}
	if err = s.locks(ctx, tx, before, after); err != nil {
		return w.Run{}, err
	}
	if err = tx.Commit(); err != nil {
		return w.Run{}, err
	}
	return r, nil
}
