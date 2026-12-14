package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"

	"gos/internal/domain/artifact"
	"gos/internal/domain/user"
)

// ContentReader must resolve credentials and approved endpoints internally.
// For images it returns original manifest/index bytes, never a tag lookup.
type ContentReader interface {
	OpenImage(context.Context, artifact.ImagePin) (io.ReadCloser, error)
	OpenFile(context.Context, artifact.FilePin) (io.ReadCloser, error)
}

func (m *ArtifactManager) VerifyContent(ctx context.Context, actor user.User, app, id string, reader ContentReader) (artifact.Check, error) {
	if err := m.authorize(ctx, actor, app, "artifact.verify"); err != nil {
		return artifact.Check{}, err
	}
	origin, err := m.registry.GetOrigin(ctx, app, id)
	if err != nil {
		return artifact.Check{}, err
	}
	if !m.hasBinding(app, origin.Output) {
		return artifact.Check{}, ErrArtifactForbidden
	}
	previous, err := m.registry.CurrentCheck(ctx, app, id)
	if err != nil {
		return artifact.Check{}, err
	}
	if origin.ArtifactID == "" {
		return previous, nil
	}
	if reader == nil {
		return artifact.Check{}, artifact.ErrInvalid
	}
	c, err := InspectArtifact(ctx, origin, reader)
	if err != nil {
		return artifact.Check{}, err
	}
	c.CheckedBy = actor.ID
	return m.registry.AppendCheck(ctx, app, previous.ID, c)
}

// InspectArtifact re-reads immutable content without changing the evidence
// chain. Its caller must first authorize the exact origin and location.
func InspectArtifact(ctx context.Context, origin artifact.Origin, reader ContentReader) (artifact.Check, error) {
	if reader == nil {
		return artifact.Check{}, artifact.ErrInvalid
	}
	c := artifact.Check{OriginID: origin.ID, LocationID: origin.LocationID, State: artifact.Unavailable}
	var err error
	var src io.ReadCloser
	o := origin.Output
	switch o.Kind {
	case artifact.Image:
		pin, pinErr := o.ImagePin()
		if pinErr != nil {
			return artifact.Check{}, pinErr
		}
		src, err = reader.OpenImage(ctx, pin)
	case artifact.File:
		pin, pinErr := o.FilePin()
		if pinErr != nil {
			return artifact.Check{}, pinErr
		}
		src, err = reader.OpenFile(ctx, pin)
	default:
		return artifact.Check{}, artifact.ErrInvalid
	}
	if err == nil && src != nil {
		hash := sha256.New()
		n, readErr := io.Copy(hash, src)
		closeErr := src.Close()
		if readErr == nil && closeErr == nil {
			c.ObservedSHA256 = hex.EncodeToString(hash.Sum(nil))
			c.ObservedSize = n
			c.State = artifact.Mismatch
			if c.ObservedSHA256 == o.SHA256 && (o.SizeBytes == nil || n == *o.SizeBytes) {
				c.State = artifact.ContentMatched
			}
		}
	}
	if ctx.Err() != nil {
		return artifact.Check{}, ctx.Err()
	}
	return c, nil
}

// SourceVerifier is supplied by the platform, never by an API request.
// It must validate the evidence against this exact origin, bytes and location.
type SourceVerifier interface {
	VerifySource(context.Context, artifact.Origin, artifact.Check) (evidenceID string, expires time.Time, err error)
}

func (m *ArtifactManager) VerifyOrigin(ctx context.Context, actor user.User, app, id string, reader ContentReader, proof SourceVerifier) (artifact.Check, error) {
	if err := m.authorize(ctx, actor, app, "artifact.verify"); err != nil {
		return artifact.Check{}, err
	}
	o, err := m.registry.GetOrigin(ctx, app, id)
	if err != nil {
		return artifact.Check{}, err
	}
	if actor.ID == o.ActorID {
		return artifact.Check{}, ErrArtifactForbidden
	}
	check, err := m.VerifyContent(ctx, actor, app, id, reader)
	if err != nil || check.State != artifact.ContentMatched {
		return check, err
	}
	prev := check.ID
	check.State = artifact.Untrusted
	if o.Source.Kind == artifact.CI {
		if m.attempts == nil {
			return m.registry.AppendCheck(ctx, app, prev, check)
		}
		ok, err := m.attempts.AllowsArtifactAttempt(ctx, app, o.ActorID, o.Source)
		if err != nil {
			return artifact.Check{}, err
		}
		if !ok {
			return m.registry.AppendCheck(ctx, app, prev, check)
		}
	}
	if proof != nil {
		evidence, expires, err := proof.VerifySource(ctx, o, check)
		if err == nil {
			check.State, check.EvidenceID, check.ExpiresAt = artifact.Verified, evidence, expires.UTC()
			if !check.Allows(o, time.Now()) {
				check.State, check.EvidenceID, check.ExpiresAt = artifact.Untrusted, "", time.Time{}
			}
		}
	}
	return m.registry.AppendCheck(ctx, app, prev, check)
}

// EligibleOrigin is the artifact-side gate, not deployment authorization.
func (m *ArtifactManager) EligibleOrigin(ctx context.Context, actor user.User, app, id string) (artifact.Origin, error) {
	if err := m.authorize(ctx, actor, app, "artifact.view"); err != nil {
		return artifact.Origin{}, err
	}
	o, err := m.registry.GetOrigin(ctx, app, id)
	if err != nil {
		return artifact.Origin{}, err
	}
	if !m.hasBinding(app, o.Output) || o.ArtifactID == "" {
		return artifact.Origin{}, ErrArtifactForbidden
	}
	c, err := m.registry.CurrentCheck(ctx, app, id)
	if err != nil {
		return artifact.Origin{}, err
	}
	if !c.Allows(o, time.Now()) {
		return artifact.Origin{}, ErrArtifactForbidden
	}
	disabled, err := m.registry.Disabled(ctx, app, o.ArtifactID)
	if err != nil {
		return artifact.Origin{}, err
	}
	if disabled {
		return artifact.Origin{}, ErrArtifactForbidden
	}
	return o, nil
}

func (m *ArtifactManager) CatalogStates(ctx context.Context, actor user.User, app string, items []artifact.Origin) (map[string]string, error) {
	if err := m.authorize(ctx, actor, app, "artifact.view"); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, o := range items {
		ids = append(ids, o.ID)
	}
	return m.registry.OriginStates(ctx, app, ids, time.Now())
}
