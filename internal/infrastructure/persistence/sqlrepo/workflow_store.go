package sqlrepo

import (
	"context"
	"database/sql"

	w "gos/internal/domain/workflow"
)

type WorkflowStore struct {
	db     *sql.DB
	driver string
}

func NewWorkflowStore(db *sql.DB, driver string) *WorkflowStore { return &WorkflowStore{db, driver} }

func (s *WorkflowStore) InitSchema(ctx context.Context) error {
	suffix := ""
	switch s.driver {
	case "mysql":
		suffix = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	case "sqlite":
	default:
		return w.ErrInvalid
	}
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS workflow_version (
 application_id VARCHAR(64) NOT NULL,
 template_key VARCHAR(48) NOT NULL,
 revision VARCHAR(48) NOT NULL,
 plan_hash CHAR(64) NOT NULL,
 snapshot_json MEDIUMTEXT NOT NULL,
 PRIMARY KEY(application_id,template_key,revision),
 UNIQUE(application_id,plan_hash)
 )`,
		`CREATE TABLE IF NOT EXISTS workflow_lock (
 application_id VARCHAR(64) NOT NULL,
 environment_id VARCHAR(128) NOT NULL,
 resource_id VARCHAR(128) NOT NULL,
 attempt_id VARCHAR(128) NOT NULL UNIQUE,
 PRIMARY KEY(application_id,environment_id,resource_id)
 )`,
	} {
		if _, err := s.db.ExecContext(ctx, ddl+suffix); err != nil {
			return err
		}
	}
	return nil
}

func (s *WorkflowStore) Publish(ctx context.Context, v w.Version) error {
	def, err := v.Definition()
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO workflow_version(application_id,template_key,revision,plan_hash,snapshot_json) VALUES(?,?,?,?,?)`, def.App, def.Ref.Key, def.Ref.Version, v.Hash(), v.Storage())
	if err != nil && isDuplicateKeyError(s.driver, err) {
		return w.ErrConflict
	}
	return err
}
