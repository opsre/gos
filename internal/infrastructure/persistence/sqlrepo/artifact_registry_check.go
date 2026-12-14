package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gos/internal/domain/artifact"
)

func (r *ArtifactRegistry) CurrentCheck(ctx context.Context, appID, originID string) (artifact.Check, error) {
	var check artifact.Check
	var at int64
	err := r.db.QueryRowContext(ctx, `SELECT c.id,c.origin_id,COALESCE(o.location_id,''),c.state,c.checked_by,c.checked_at,
 COALESCE(e.observed_sha256,''),COALESCE(e.observed_size,0)
 FROM artifact_check c JOIN artifact_origin o ON o.id=c.origin_id AND o.application_id=c.application_id
 LEFT JOIN artifact_evidence e ON e.check_id=c.id
 WHERE c.application_id=? AND c.origin_id=?
 AND NOT EXISTS (SELECT 1 FROM artifact_evidence newer WHERE newer.previous_id=c.id)`, appID, originID).
		Scan(&check.ID, &check.OriginID, &check.LocationID, &check.State, &check.CheckedBy, &at, &check.ObservedSHA256, &check.ObservedSize)
	if errors.Is(err, sql.ErrNoRows) {
		return artifact.Check{}, artifact.ErrNotFound
	}
	check.CheckedAt = time.Unix(0, at).UTC()
	return check, err
}

// Every check has at most one successor. Late observations cannot
// overwrite a newer result, even when clocks disagree.
func (r *ArtifactRegistry) AppendCheck(ctx context.Context, appID, previous string, c artifact.Check) (artifact.Check, error) {
	current, err := r.CurrentCheck(ctx, appID, c.OriginID)
	if err != nil {
		return artifact.Check{}, err
	}
	if current.ID != previous || current.LocationID != c.LocationID {
		return artifact.Check{}, artifact.ErrConflict
	}
	if c.CheckedBy == "" || c.LocationID == "" {
		return artifact.Check{}, artifact.ErrInvalid
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return artifact.Check{}, err
	}
	defer tx.Rollback()
	c.ID = artifactID("chk")
	c.CheckedAt = r.now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO artifact_check (id,application_id,origin_id,state,checked_by,checked_at)
 VALUES (?,?,?,?,?,?)`, c.ID, appID, c.OriginID, c.State, c.CheckedBy, c.CheckedAt.UnixNano())
	if err != nil {
		return artifact.Check{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO artifact_evidence (check_id,previous_id,observed_sha256,observed_size)
 VALUES (?,?,?,?)`, c.ID, previous, c.ObservedSHA256, c.ObservedSize)
	if err != nil {
		if isDuplicateKeyError(r.driver, err) {
			return artifact.Check{}, artifact.ErrConflict
		}
		return artifact.Check{}, err
	}
	if err := tx.Commit(); err != nil {
		return artifact.Check{}, err
	}
	return c, nil
}
