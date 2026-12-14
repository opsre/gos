package sqlrepo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gos/internal/domain/artifact"
)

type ArtifactRegistry struct {
	db     *sql.DB
	driver string
	now    func() time.Time
}

func NewArtifactRegistry(db *sql.DB, driver string) *ArtifactRegistry {
	return &ArtifactRegistry{db: db, driver: driver, now: time.Now}
}

var _ artifact.Registry = (*ArtifactRegistry)(nil)

// InitSchema only creates independent v2 tables. Each statement can be
// repeated after an interrupted MySQL DDL run (DDL may commit implicitly).
func (r *ArtifactRegistry) InitSchema(ctx context.Context) error {
	suffix := ""
	switch r.driver {
	case "sqlite":
	case "mysql":
		suffix = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"
	default:
		return fmt.Errorf("unsupported artifact database driver %q", r.driver)
	}
	for _, ddl := range artifactSchema {
		if _, err := r.db.ExecContext(ctx, ddl+suffix); err != nil {
			return fmt.Errorf("initialize artifact registry: %w", err)
		}
	}
	return nil
}

var artifactSchema = []string{
	`CREATE TABLE IF NOT EXISTS artifact_import (
 application_id VARCHAR(64) NOT NULL,
 batch_id VARCHAR(128) NOT NULL,
 actor_id VARCHAR(64) NOT NULL,
 revision VARCHAR(128) NOT NULL,
 created_at BIGINT NOT NULL,
 PRIMARY KEY (application_id,batch_id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_attempt (
 application_id VARCHAR(64) NOT NULL,
 attempt_id VARCHAR(128) NOT NULL,
 actor_id VARCHAR(64) NOT NULL,
 revision VARCHAR(128) NOT NULL,
 PRIMARY KEY (application_id,attempt_id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_registration (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 actor_id VARCHAR(64) NOT NULL,
 request_key VARCHAR(128) NOT NULL,
 fingerprint CHAR(64) NOT NULL,
 receipt_json TEXT NOT NULL,
 created_at BIGINT NOT NULL,
 UNIQUE (application_id,actor_id,request_key),
 UNIQUE (application_id,id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_content (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 kind VARCHAR(16) NOT NULL,
 sha256 CHAR(64) NOT NULL,
 created_at BIGINT NOT NULL,
 UNIQUE (application_id,kind,sha256),
 UNIQUE (application_id,id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_location (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 artifact_id VARCHAR(64) NOT NULL,
 repository_id VARCHAR(64) NOT NULL,
 locator_hash CHAR(64) NOT NULL,
 object_path TEXT NOT NULL,
 object_version VARCHAR(256) NOT NULL,
 created_at BIGINT NOT NULL,
 UNIQUE (artifact_id,repository_id,locator_hash),
 UNIQUE (application_id,artifact_id,id),
 FOREIGN KEY (application_id,artifact_id) REFERENCES artifact_content(application_id,id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_origin (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 source_kind VARCHAR(16) NOT NULL,
 source_id VARCHAR(128) NOT NULL,
 output_name VARCHAR(128) NOT NULL,
 registration_id VARCHAR(64) NOT NULL,
 actor_id VARCHAR(64) NOT NULL,
 revision VARCHAR(128) NOT NULL,
 kind VARCHAR(16) NOT NULL,
 version_label VARCHAR(128) NOT NULL,
 declaration_json TEXT NOT NULL,
 artifact_id VARCHAR(64),
 location_id VARCHAR(64),
 created_at BIGINT NOT NULL,
 UNIQUE (application_id,source_kind,source_id,output_name),
 UNIQUE (application_id,id),
 CHECK ((artifact_id IS NULL) = (location_id IS NULL)),
 FOREIGN KEY (application_id,registration_id) REFERENCES artifact_registration(application_id,id),
 FOREIGN KEY (application_id,artifact_id,location_id) REFERENCES artifact_location(application_id,artifact_id,id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_check (
 id VARCHAR(64) PRIMARY KEY,
 application_id VARCHAR(64) NOT NULL,
 origin_id VARCHAR(64) NOT NULL,
 state VARCHAR(32) NOT NULL,
 checked_by VARCHAR(64) NOT NULL,
 checked_at BIGINT NOT NULL,
 FOREIGN KEY (application_id,origin_id) REFERENCES artifact_origin(application_id,id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_evidence (
 check_id VARCHAR(64) PRIMARY KEY,
 previous_id VARCHAR(64) NOT NULL UNIQUE,
 observed_sha256 CHAR(64) NOT NULL,
 observed_size BIGINT NOT NULL,
 FOREIGN KEY (check_id) REFERENCES artifact_check(id),
 FOREIGN KEY (previous_id) REFERENCES artifact_check(id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_attestation (
 check_id VARCHAR(64) PRIMARY KEY,
 evidence_id VARCHAR(128) NOT NULL,
 expires_at BIGINT NOT NULL,
 FOREIGN KEY (check_id) REFERENCES artifact_check(id)
)`,
	`CREATE TABLE IF NOT EXISTS artifact_disabled (
 application_id VARCHAR(64) NOT NULL,
 artifact_id VARCHAR(64) NOT NULL,
 actor_id VARCHAR(64) NOT NULL,
 disabled_at BIGINT NOT NULL,
 PRIMARY KEY (application_id,artifact_id),
 FOREIGN KEY (application_id,artifact_id) REFERENCES artifact_content(application_id,id)
)`,
}
