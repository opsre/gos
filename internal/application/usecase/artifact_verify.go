package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"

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
	c := artifact.Check{OriginID: id, LocationID: origin.LocationID, CheckedBy: actor.ID, State: artifact.Unavailable}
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
	return m.registry.AppendCheck(ctx, app, previous.ID, c)
}
