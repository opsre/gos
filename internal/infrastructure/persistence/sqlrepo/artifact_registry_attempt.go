package sqlrepo

import (
	"context"
	"database/sql"
	"errors"

	"gos/internal/domain/artifact"
)

// BindArtifactAttempt is a platform-only port for a producer. No public API
// creates grants, and a retry cannot change an attempt's reporter or revision.
func (r *ArtifactRegistry) BindArtifactAttempt(ctx context.Context, appID, actorID string, source artifact.Source) error {
	if source.Kind != artifact.CI || source.ID == "" || actorID == "" || appID == "" {
		return artifact.ErrInvalid
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO artifact_attempt
 (application_id,attempt_id,actor_id,revision) VALUES (?,?,?,?)`, appID, source.ID, actorID, source.Revision)
	if err == nil || !isDuplicateKeyError(r.driver, err) {
		return err
	}
	allowed, err := r.AllowsArtifactAttempt(ctx, appID, actorID, source)
	if err != nil {
		return err
	}
	if !allowed {
		return artifact.ErrConflict
	}
	return nil
}

func (r *ArtifactRegistry) AllowsArtifactAttempt(ctx context.Context, appID, actorID string, source artifact.Source) (bool, error) {
	var actor, rev string
	err := r.db.QueryRowContext(ctx, `SELECT actor_id,revision FROM artifact_attempt WHERE application_id=? AND attempt_id=?`, appID, source.ID).Scan(&actor, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && source.Kind == artifact.CI && actor == actorID && rev == source.Revision, err
}
