package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"gos/internal/domain/artifact"
)

func (r *ArtifactRegistry) CurrentCheck(ctx context.Context, appID, originID string) (artifact.Check, error) {
	var check artifact.Check
	var at, expires int64
	err := r.db.QueryRowContext(ctx, `SELECT c.id,c.origin_id,COALESCE(o.location_id,''),c.state,c.checked_by,c.checked_at,
 COALESCE(e.observed_sha256,''),COALESCE(e.observed_size,0),COALESCE(a.evidence_id,''),COALESCE(a.expires_at,0)
 FROM artifact_check c JOIN artifact_origin o ON o.id=c.origin_id AND o.application_id=c.application_id
 LEFT JOIN artifact_evidence e ON e.check_id=c.id
 LEFT JOIN artifact_attestation a ON a.check_id=c.id
 WHERE c.application_id=? AND c.origin_id=?
 AND NOT EXISTS (SELECT 1 FROM artifact_evidence newer WHERE newer.previous_id=c.id)`, appID, originID).
		Scan(&check.ID, &check.OriginID, &check.LocationID, &check.State, &check.CheckedBy, &at, &check.ObservedSHA256, &check.ObservedSize, &check.EvidenceID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return artifact.Check{}, artifact.ErrNotFound
	}
	check.CheckedAt = time.Unix(0, at).UTC()
	if expires > 0 {
		check.ExpiresAt = time.Unix(0, expires).UTC()
	}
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
	switch c.State {
	case artifact.ContentMatched, artifact.Mismatch, artifact.Unavailable, artifact.Untrusted:
		if c.EvidenceID != "" || !c.ExpiresAt.IsZero() {
			return artifact.Check{}, artifact.ErrInvalid
		}
	case artifact.Verified:
		origin, err := r.GetOrigin(ctx, appID, c.OriginID)
		if err != nil {
			return artifact.Check{}, err
		}
		if current.State != artifact.ContentMatched || current.ObservedSHA256 != c.ObservedSHA256 || current.ObservedSize != c.ObservedSize || !c.Allows(origin, r.now()) {
			return artifact.Check{}, artifact.ErrInvalid
		}
	default:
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
	if c.State == artifact.Verified {
		_, err = tx.ExecContext(ctx, "INSERT INTO artifact_attestation (check_id,evidence_id,expires_at) VALUES (?,?,?)", c.ID, c.EvidenceID, c.ExpiresAt.UnixNano())
		if err != nil {
			return artifact.Check{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return artifact.Check{}, err
	}
	return c, nil
}

// OriginStates fetches the current state of one bounded list page in one query.
func (r *ArtifactRegistry) OriginStates(ctx context.Context, app string, ids []string, now time.Time) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > 100 {
		return nil, artifact.ErrInvalid
	}
	args := []any{now.UnixNano(), app}
	for _, id := range ids {
		args = append(args, id)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := r.db.QueryContext(ctx, `SELECT o.id, CASE WHEN d.artifact_id IS NOT NULL THEN 'disabled'
 WHEN c.state='verified' AND COALESCE(a.expires_at,0)<=? THEN 'expired'
 ELSE c.state END
 FROM artifact_origin o JOIN artifact_check c ON o.id=c.origin_id AND o.application_id=c.application_id
 LEFT JOIN artifact_attestation a ON a.check_id=c.id
 LEFT JOIN artifact_disabled d ON o.application_id=d.application_id AND o.artifact_id=d.artifact_id
 WHERE o.application_id=? AND o.id IN (`+marks+`)
 AND NOT EXISTS (SELECT 1 FROM artifact_evidence e WHERE e.previous_id=c.id)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return nil, err
		}
		out[id] = state
	}
	return out, rows.Err()
}
