package sqlrepo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	mysql "github.com/go-sql-driver/mysql"
	"gos/internal/domain/artifact"
	"modernc.org/sqlite"
)

func artifactID(prefix string) string {
	var b [16]byte
	rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Acquire the unique row before comparing it. Do not suppress other errors
// (e.g. foreign key errors) or overwrite the existing declaration on replay.
func (r *ArtifactRegistry) insertOnce(ctx context.Context, tx *sql.Tx, stmt string, args ...any) error {
	switch r.driver {
	case "mysql":
		stmt += " ON DUPLICATE KEY UPDATE application_id=application_id"
	case "sqlite":
		stmt += " ON CONFLICT DO NOTHING"
	default:
		return fmt.Errorf("unsupported artifact database driver %q", r.driver)
	}
	_, err := tx.ExecContext(ctx, stmt, args...)
	return err
}

// Register is a local transaction only. Never retry an ambiguous commit.
func (r *ArtifactRegistry) Register(ctx context.Context, raw artifact.Registration) (artifact.Receipt, error) {
	req, err := raw.Normalize()
	if err != nil {
		return artifact.Receipt{}, err
	}
	data, err := json.Marshal(req)
	if err != nil {
		return artifact.Receipt{}, err
	}
	hash := fingerprint(data)
	for attempt := 0; ; attempt++ {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return artifact.Receipt{}, err
		}
		result, err := r.register(ctx, tx, req, hash)
		if err == nil {
			if err := tx.Commit(); err != nil {
				return artifact.Receipt{}, err
			}
			return result, nil
		}
		_ = tx.Rollback()
		if attempt >= 6 || !artifactWriteContended(err) {
			return artifact.Receipt{}, err
		}
		select {
		case <-ctx.Done():
			return artifact.Receipt{}, ctx.Err()
		case <-time.After((5 * time.Millisecond) << attempt):
		}
	}
}

func artifactWriteContended(err error) bool {
	var my *mysql.MySQLError
	var sq *sqlite.Error
	return (errors.As(err, &my) && my.Number == 1213) || (errors.As(err, &sq) && sq.Code()&0xff == 5)
}

// InnoDB's default repeatable-read snapshot can predate a concurrent insert.
// Read the winning row using a current read after insertOnce.
func (r *ArtifactRegistry) current(query string) string {
	if r.driver == "mysql" {
		return query + " FOR UPDATE"
	}
	return query
}

func (r *ArtifactRegistry) register(ctx context.Context, tx *sql.Tx, req artifact.Registration, hash string) (artifact.Receipt, error) {
	now := r.now().UTC().UnixNano()
	result := artifact.Receipt{ID: artifactID("reg")}
	err := r.insertOnce(ctx, tx, `INSERT INTO artifact_registration
 (id,application_id,actor_id,request_key,fingerprint,receipt_json,created_at)
 VALUES (?,?,?,?,?,?,?)`, result.ID, req.ApplicationID, req.ActorID, req.RequestKey, hash, "", now)
	if err != nil {
		return artifact.Receipt{}, err
	}
	var id, prior, receipt string
	err = tx.QueryRowContext(ctx, r.current(`SELECT id,fingerprint,receipt_json FROM artifact_registration
 WHERE application_id=? AND actor_id=? AND request_key=?`), req.ApplicationID, req.ActorID, req.RequestKey).Scan(&id, &prior, &receipt)
	if err != nil {
		return artifact.Receipt{}, err
	}
	if prior != hash {
		return artifact.Receipt{}, artifact.ErrConflict
	}
	if id != result.ID {
		var stored artifact.Receipt
		if err := json.Unmarshal([]byte(receipt), &stored); err != nil {
			return artifact.Receipt{}, err
		}
		return stored, nil
	}
	if req.Source.Kind == artifact.External {
		if err := r.claimImport(ctx, tx, req, now); err != nil {
			return artifact.Receipt{}, err
		}
	}
	for _, o := range req.Outputs {
		row, err := r.registerOutput(ctx, tx, req, o, result.ID, now)
		if err != nil {
			return artifact.Receipt{}, err
		}
		result.Results = append(result.Results, row)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return artifact.Receipt{}, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE artifact_registration SET receipt_json=? WHERE id=?", string(encoded), result.ID)
	return result, err
}

// An import batch belongs to its original operator and revision. Do not
// allow a second uploader to append a new output to someone else's batch.
func (r *ArtifactRegistry) claimImport(ctx context.Context, tx *sql.Tx, req artifact.Registration, now int64) error {
	err := r.insertOnce(ctx, tx, `INSERT INTO artifact_import (application_id,batch_id,actor_id,revision,created_at)
 VALUES (?,?,?,?,?)`, req.ApplicationID, req.Source.ID, req.ActorID, req.Source.Revision, now)
	if err != nil {
		return err
	}
	var actor, revision string
	err = tx.QueryRowContext(ctx, r.current(`SELECT actor_id,revision FROM artifact_import
 WHERE application_id=? AND batch_id=?`), req.ApplicationID, req.Source.ID).Scan(&actor, &revision)
	if err != nil {
		return err
	}
	if actor != req.ActorID || revision != req.Source.Revision {
		return artifact.ErrConflict
	}
	return nil
}

func (r *ArtifactRegistry) resolveLocation(ctx context.Context, tx *sql.Tx, key artifact.ContentKey, l artifact.Location, now int64) (string, string, error) {
	err := r.insertOnce(ctx, tx, `INSERT INTO artifact_content (id,application_id,kind,sha256,created_at)
 VALUES (?,?,?,?,?)`, artifactID("art"), key.ApplicationID, key.Kind, key.SHA256, now)
	if err != nil {
		return "", "", err
	}
	var contentID string
	err = tx.QueryRowContext(ctx, r.current(`SELECT id FROM artifact_content
 WHERE application_id=? AND kind=? AND sha256=?`), key.ApplicationID, key.Kind, key.SHA256).Scan(&contentID)
	if err != nil {
		return "", "", err
	}
	// Normalized locations cannot contain NUL.
	hash := fingerprint([]byte(l.Path + "\x00" + l.ObjectVersion))
	err = r.insertOnce(ctx, tx, `INSERT INTO artifact_location
 (id,application_id,artifact_id,repository_id,locator_hash,object_path,object_version,created_at)
 VALUES (?,?,?,?,?,?,?,?)`, artifactID("loc"), key.ApplicationID, contentID, l.RepositoryID, hash, l.Path, l.ObjectVersion, now)
	if err != nil {
		return "", "", err
	}
	var locID, path, version string
	err = tx.QueryRowContext(ctx, r.current(`SELECT id,object_path,object_version FROM artifact_location
 WHERE artifact_id=? AND repository_id=? AND locator_hash=?`), contentID, l.RepositoryID, hash).Scan(&locID, &path, &version)
	if err != nil {
		return "", "", err
	}
	if path != l.Path || version != l.ObjectVersion {
		return "", "", artifact.ErrConflict
	}
	return contentID, locID, nil
}

func (r *ArtifactRegistry) registerOutput(ctx context.Context, tx *sql.Tx, req artifact.Registration, o artifact.Output, regID string, now int64) (artifact.Result, error) {
	row := artifact.Result{Name: o.Name, State: artifact.MissingDigest}
	if key, ok := o.ContentKey(req.ApplicationID); ok {
		artID, locID, err := r.resolveLocation(ctx, tx, key, o.Location, now)
		if err != nil {
			return row, err
		}
		row.ArtifactID, row.LocationID, row.State = artID, locID, artifact.Pending
	}
	data, err := json.Marshal(o)
	if err != nil {
		return row, err
	}
	key := req.OriginKey(o.Name)
	candidate := artifactID("org")
	err = r.insertOnce(ctx, tx, `INSERT INTO artifact_origin
 (id,application_id,source_kind,source_id,output_name,registration_id,actor_id,revision,
 kind,version_label,declaration_json,artifact_id,location_id,created_at)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),NULLIF(?,''),?)`, candidate, key.ApplicationID, key.SourceKind, key.SourceID, key.Name,
		regID, req.ActorID, req.Source.Revision, o.Kind, o.Version, string(data), row.ArtifactID, row.LocationID, now)
	if err != nil {
		return row, err
	}
	var declared, revision string
	err = tx.QueryRowContext(ctx, r.current(`SELECT id,declaration_json,revision FROM artifact_origin
 WHERE application_id=? AND source_kind=? AND source_id=? AND output_name=?`),
		key.ApplicationID, key.SourceKind, key.SourceID, key.Name).Scan(&row.OriginID, &declared, &revision)
	if err != nil {
		return row, err
	}
	if declared != string(data) || revision != req.Source.Revision {
		return row, artifact.ErrConflict
	}
	if candidate == row.OriginID {
		_, err = tx.ExecContext(ctx, `INSERT INTO artifact_check
  (id,application_id,origin_id,state,checked_by,checked_at) VALUES (?,?,?,?,?,?)`,
			artifactID("chk"), req.ApplicationID, row.OriginID, row.State, "", now)
	}
	return row, err
}

func (r *ArtifactRegistry) GetOrigin(ctx context.Context, appID, id string) (artifact.Origin, error) {
	return scanArtifactOrigin(r.db.QueryRowContext(ctx, selectArtifactOrigin+" WHERE application_id=? AND id=?", appID, id))
}

const selectArtifactOrigin = `SELECT id,application_id,actor_id,source_kind,source_id,revision,
 declaration_json,COALESCE(artifact_id,''),COALESCE(location_id,''),created_at FROM artifact_origin`

func (r *ArtifactRegistry) FindOutput(ctx context.Context, key artifact.OriginKey) (artifact.Origin, error) {
	return scanArtifactOrigin(r.db.QueryRowContext(ctx, selectArtifactOrigin+
		" WHERE application_id=? AND source_kind=? AND source_id=? AND output_name=?",
		key.ApplicationID, key.SourceKind, key.SourceID, key.Name))
}

func scanArtifactOrigin(row scanner) (artifact.Origin, error) {
	var item artifact.Origin
	var data string
	var created int64
	err := row.Scan(&item.ID, &item.ApplicationID, &item.ActorID,
		&item.Source.Kind, &item.Source.ID, &item.Source.Revision, &data, &item.ArtifactID, &item.LocationID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return artifact.Origin{}, artifact.ErrNotFound
	}
	if err != nil {
		return artifact.Origin{}, err
	}
	if err := json.Unmarshal([]byte(data), &item.Output); err != nil {
		return artifact.Origin{}, err
	}
	item.CreatedAt = time.Unix(0, created).UTC()
	return item, nil
}

// ListOrigins uses immutable origin IDs as a stable cursor. It never joins
// release tables, mutable application settings or the credential store.
func (r *ArtifactRegistry) ListOrigins(ctx context.Context, appID, artifactID, after string, limit int) ([]artifact.Origin, error) {
	if appID == "" || artifactID == "" || limit < 1 || limit > 101 {
		return nil, artifact.ErrInvalid
	}
	rows, err := r.db.QueryContext(ctx, selectArtifactOrigin+
		" WHERE application_id=? AND artifact_id=? AND id>? ORDER BY id LIMIT ?", appID, artifactID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]artifact.Origin, 0, limit)
	for rows.Next() {
		item, err := scanArtifactOrigin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *ArtifactRegistry) Disable(ctx context.Context, appID, id, actorID string) error {
	if actorID == "" {
		return artifact.ErrInvalid
	}
	_, err := r.Disabled(ctx, appID, id)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO artifact_disabled (application_id,artifact_id,actor_id,disabled_at) VALUES (?,?,?,?)`, appID, id, actorID, r.now().UTC().UnixNano())
	if err != nil && isDuplicateKeyError(r.driver, err) {
		return nil
	}
	return err
}

func (r *ArtifactRegistry) Disabled(ctx context.Context, appID, id string) (bool, error) {
	var disabled bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM artifact_disabled d WHERE d.application_id=a.application_id AND d.artifact_id=a.id)
 FROM artifact_content a WHERE a.application_id=? AND a.id=?`, appID, id).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, artifact.ErrNotFound
	}
	return disabled, err
}

func (r *ArtifactRegistry) ListDeclarations(ctx context.Context, app string, f artifact.Filter) ([]artifact.Origin, error) {
	if app == "" || f.Limit < 1 || f.Limit > 100 {
		return nil, artifact.ErrInvalid
	}
	query := selectArtifactOrigin + " WHERE application_id=? AND id>?"
	args := []any{app, f.After}
	if f.Kind != "" {
		query += " AND kind=?"
		args = append(args, f.Kind)
	}
	if f.Version != "" {
		query += " AND version_label=?"
		args = append(args, f.Version)
	}
	if f.Source != "" {
		query += " AND source_kind=?"
		args = append(args, f.Source)
	}
	rows, err := r.db.QueryContext(ctx, query+" ORDER BY id LIMIT ?", append(args, f.Limit+1)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]artifact.Origin, 0, f.Limit+1)
	for rows.Next() {
		item, err := scanArtifactOrigin(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
